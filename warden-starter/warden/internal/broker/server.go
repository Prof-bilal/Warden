package broker

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/policy"
)

const (
	maxTier1Concurrent = 4
	maxExecuteBodySize = 256 << 10
)

// Config configures a host-side broker instance.
type Config struct {
	Broker              *policy.Broker
	Profiles            map[string]policy.SecretProfile
	ExtraSecrets        []string
	SessionDir          string
	Workspace           string
	PolicyPath          string
	StateDir            string
	Logger              *audit.Logger
	HasUnappliedChanges func() (bool, error)
	WaitForConsole      time.Duration
	HTTPClient          *http.Client
	NpmBin              string
	NpmExtraEnv         []string
}

// ExecuteRequest is sent by `warden agent exec` to POST /v1/execute.
type ExecuteRequest struct {
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	Tarball string `json:"tarball,omitempty"`
	Path    string `json:"path,omitempty"`
}

// ExecuteResponse is returned by POST /v1/execute for both success and errors.
type ExecuteResponse struct {
	ExitCode    int    `json:"exit_code"`
	Stdout      string `json:"stdout,omitempty"`
	Stderr      string `json:"stderr,omitempty"`
	OutsidePath string `json:"outside_path,omitempty"`
	Error       string `json:"error,omitempty"`
	RequestID   string `json:"request_id,omitempty"`
}

// Server hosts the sandbox-facing HTTP broker and (when Broker != nil) the
// operator-facing console endpoint.
type Server struct {
	cfg              Config
	endpoint         string
	sessionToken     string
	profileSecrets   map[string]string
	recipeSecrets    map[string]string
	extraBlockedDirs []string

	listener   net.Listener
	httpServer *http.Server
	httpClient *http.Client
	transport  *http.Transport
	ledger     *consoleLedger
	tier1Sem   chan struct{}

	outsideMu    sync.Mutex
	outsideFiles int
	outsideBytes int64
}

// Start launches the sandbox-facing broker (and operator console socket when
// cfg.Broker != nil), returning a Server whose Endpoint() is placed in WARDEN_AGENT_SOCKET.
func Start(cfg Config) (*Server, error) {
	srv, err := buildServer(cfg)
	if err != nil {
		return nil, err
	}

	ln, endpoint, sessionToken, err := listenSandboxEndpoint(cfg.SessionDir)
	if err != nil {
		srv.closeLedger()
		return nil, err
	}

	srv.endpoint = endpoint
	srv.sessionToken = sessionToken
	srv.listener = ln
	srv.httpServer = &http.Server{
		Handler:           srv.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      0,
		MaxHeaderBytes:    8192,
	}
	go func() {
		_ = srv.httpServer.Serve(ln)
	}()
	return srv, nil
}

// Handler builds a fail-closed http.Handler for unit tests and legacy delegation.
func Handler(cfg Config) http.Handler {
	srv, err := buildServer(cfg)
	if err != nil {
		msg := err.Error()
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, msg, http.StatusInternalServerError)
		})
	}
	return srv.routes()
}

func buildServer(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		return nil, fmt.Errorf("secret broker requires an audit logger")
	}

	profileSecrets := make(map[string]string, len(cfg.Profiles))
	for name, p := range cfg.Profiles {
		v := os.Getenv(p.Env)
		if v == "" {
			return nil, fmt.Errorf("secret profile %q has no credential", name)
		}
		if strings.ContainsAny(v, "\r\n") {
			return nil, fmt.Errorf("invalid credential header")
		}
		profileSecrets[name] = v
	}

	recipeSecrets := make(map[string]string)
	if cfg.Broker != nil {
		for name, r := range cfg.Broker.Recipes {
			if r.Risk == "deny" {
				continue
			}
			v := os.Getenv(r.BearerEnv)
			if v == "" {
				return nil, fmt.Errorf("broker recipe %q credential %q is unset", name, r.BearerEnv)
			}
			if strings.ContainsAny(v, "\r\n") {
				return nil, fmt.Errorf("broker recipe %q credential %q contains newline", name, r.BearerEnv)
			}
			recipeSecrets[name] = v
		}
	}

	var transport *http.Transport
	client := cfg.HTTPClient
	if client == nil {
		transport = &http.Transport{
			Proxy:                 nil,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			DialContext:           PublicDial,
			ResponseHeaderTimeout: 10 * time.Second,
		}
		client = &http.Client{
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	var ledger *consoleLedger
	var extraBlocked []string
	if cfg.Broker != nil {
		var err error
		ledger, err = newConsoleLedger(cfg)
		if err != nil {
			if transport != nil {
				transport.CloseIdleConnections()
			}
			return nil, err
		}
		if ledger.stateDir != "" {
			extraBlocked = append(extraBlocked, ledger.stateDir)
		}
		if cfg.PolicyPath != "" {
			extraBlocked = append(extraBlocked, cfg.PolicyPath)
		}
	}

	return &Server{
		cfg:              cfg,
		profileSecrets:   profileSecrets,
		recipeSecrets:    recipeSecrets,
		extraBlockedDirs: extraBlocked,
		httpClient:       client,
		transport:        transport,
		ledger:           ledger,
		tier1Sem:         make(chan struct{}, maxTier1Concurrent),
	}, nil
}

// Endpoint returns the sandbox-facing broker socket path or Windows tcp:// endpoint.
func (s *Server) Endpoint() string { return s.endpoint }

// Close shuts down the sandbox and operator listeners and removes session files.
func (s *Server) Close() error {
	var firstErr error
	if s.httpServer != nil {
		if err := s.httpServer.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	} else if s.listener != nil {
		if err := s.listener.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if s.transport != nil {
		s.transport.CloseIdleConnections()
	}
	if s.endpoint != "" && !strings.HasPrefix(s.endpoint, "tcp://") {
		_ = os.Remove(s.endpoint)
	}
	if err := s.closeLedger(); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func (s *Server) closeLedger() error {
	if s.ledger == nil {
		return nil
	}
	return s.ledger.Close()
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/profiles/", s.handleLegacyProfile)
	mux.HandleFunc("/v1/execute", s.handleExecute)
	return mux
}

func (s *Server) allSecrets() []string {
	out := make([]string, 0, len(s.profileSecrets)+len(s.recipeSecrets)+len(s.cfg.ExtraSecrets)+1)
	for _, v := range s.profileSecrets {
		if v != "" {
			out = append(out, v)
		}
	}
	for _, v := range s.recipeSecrets {
		if v != "" {
			out = append(out, v)
		}
	}
	for _, v := range s.cfg.ExtraSecrets {
		if v != "" {
			out = append(out, v)
		}
	}
	if s.sessionToken != "" {
		out = append(out, s.sessionToken)
	}
	return out
}

func (s *Server) checkSandboxAuth(r *http.Request) bool {
	if s.sessionToken == "" {
		return true
	}
	got := r.Header.Get("X-Warden-Agent-Session")
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.sessionToken)) == 1
}

func (s *Server) handleLegacyProfile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/profiles/")
	profile, ok := s.cfg.Profiles[name]
	if !s.checkSandboxAuth(r) {
		ok = false
	}
	if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/profiles/") || r.URL.RawQuery != "" || r.ContentLength != 0 || !ok {
		_ = s.cfg.Logger.Log(audit.Event{Type: "agent", Action: "secret_request", Resource: "unknown", Allowed: false, Reason: "profile request rejected"})
		http.Error(w, "profile request rejected", http.StatusForbidden)
		return
	}
	if err := s.cfg.Logger.Log(audit.Event{Type: "agent", Action: "secret_request", Resource: name, Allowed: true, Reason: "fixed HTTPS GET approved before session"}); err != nil {
		http.Error(w, "audit unavailable", http.StatusInternalServerError)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, profile.URL, nil)
	if err != nil {
		http.Error(w, "invalid profile", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.profileSecrets[name])
	res, err := s.httpClient.Do(req)
	if err != nil {
		http.Error(w, "approved upstream unavailable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxHTTPOutputBytes+1))
	if err != nil || int64(len(body)) > MaxHTTPOutputBytes {
		http.Error(w, "upstream response exceeded limit", http.StatusBadGateway)
		return
	}
	scrubbed, _ := scrubBytesMinLen(body, s.allSecrets(), 1)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(scrubbed)
}

func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeExecuteJSON(w, http.StatusMethodNotAllowed, ExecuteResponse{ExitCode: 1, Error: "method not allowed"})
		return
	}
	if !s.checkSandboxAuth(r) {
		writeExecuteJSON(w, http.StatusUnauthorized, ExecuteResponse{ExitCode: 1, Error: "unauthorized broker request"})
		return
	}
	if s.cfg.Broker == nil || s.ledger == nil {
		writeExecuteJSON(w, http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: "broker policy is not enabled"})
		return
	}

	promptID, reqID := s.ledger.nextRequestID()

	var req ExecuteRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxExecuteBodySize))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("invalid execute request: %v", err), RequestID: reqID})
		return
	}

	switch req.Kind {
	case "outside_file":
		if req.Path == "" || req.Tarball != "" || req.Name != "" {
			writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: "outside_file requires path only", RequestID: reqID})
			return
		}
		if _, isAlias := s.cfg.Broker.OutsideFiles.Allow[req.Path]; isAlias {
			if !s.acquireTier1() {
				writeExecuteJSON(w, http.StatusTooManyRequests, ExecuteResponse{ExitCode: 1, Error: "broker Tier-1 worker limit reached", RequestID: reqID})
				return
			}
			defer s.releaseTier1()
		}
		status, resp := s.executeOutsideFile(r.Context(), promptID, reqID, req.Path)
		writeExecuteJSON(w, status, resp)

	case "recipe":
		if req.Name == "" || req.Path != "" {
			writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: "recipe requires name and does not accept path", RequestID: reqID})
			return
		}
		recipe, ok := s.cfg.Broker.Recipes[req.Name]
		if !ok {
			_ = s.logBrokerEvent("request_deny", "recipe", req.Name, reqID, "deny", false, "unknown recipe")
			writeExecuteJSON(w, http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("unknown recipe %q", req.Name), RequestID: reqID})
			return
		}
		if s.cfg.Broker.DenyMatches(req.Name) || recipe.Risk == "deny" {
			_ = s.logBrokerEvent("request_deny", recipe.Kind, req.Name, reqID, "deny", false, "denied by policy")
			writeExecuteJSON(w, http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("recipe %q denied by policy", req.Name), RequestID: reqID})
			return
		}
		switch recipe.Kind {
		case "http_get":
			if req.Tarball != "" {
				writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: "http_get does not accept tarball", RequestID: reqID})
				return
			}
			riskTier := recipe.Risk
			if riskTier == "ask" {
				gKey := grantKey{Kind: "recipe", Key: req.Name}
				if s.ledger.hasSessionGrant(gKey) {
					riskTier = "session_grant"
					if err := s.logBrokerEvent("request_session_grant", "http_get", req.Name, reqID, riskTier, true, "matched session grant"); err != nil {
						writeExecuteJSON(w, http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID})
						return
					}
				} else {
					if err := s.logBrokerEvent("request_ask", "http_get", req.Name, reqID, "ask", true, "awaiting console approval"); err != nil {
						writeExecuteJSON(w, http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID})
						return
					}
					res, err := s.ledger.askApproval(r.Context(), promptID, reqID, gKey, false, false, OperatorFrame{
						Kind:    "http_get",
						Recipe:  req.Name,
						Summary: fmt.Sprintf("HTTPS GET %s (header %s)", recipe.URL, recipe.Header),
					})
					if err != nil {
						status, resp := s.mapApprovalError(err, "http_get", req.Name, reqID)
						writeExecuteJSON(w, status, resp)
						return
					}
					action := "request_ask_approved"
					if res.decision == "allow_session" {
						action = "request_session_grant"
					}
					_ = s.logBrokerEvent(action, "http_get", req.Name, reqID, "ask", true, recipe.URL)
				}
			} else {
				if err := s.logBrokerEvent("request_allow", "http_get", req.Name, reqID, "allow", true, recipe.URL); err != nil {
					writeExecuteJSON(w, http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: "audit unavailable", RequestID: reqID})
					return
				}
			}
			if !s.acquireTier1() {
				writeExecuteJSON(w, http.StatusTooManyRequests, ExecuteResponse{ExitCode: 1, Error: "broker Tier-1 worker limit reached", RequestID: reqID})
				return
			}
			defer s.releaseTier1()
			status, resp := s.executeHTTPGet(r.Context(), reqID, req.Name, recipe, riskTier)
			writeExecuteJSON(w, status, resp)

		case "npm_publish":
			if req.Tarball == "" {
				writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: "npm_publish requires --tarball", RequestID: reqID})
				return
			}
			status, resp := s.executeNPMPublish(r.Context(), promptID, reqID, req.Name, recipe, req.Tarball)
			writeExecuteJSON(w, status, resp)

		default:
			writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: "unsupported recipe kind", RequestID: reqID})
		}

	default:
		writeExecuteJSON(w, http.StatusBadRequest, ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("invalid execute kind %q", req.Kind), RequestID: reqID})
	}
}

func (s *Server) acquireTier1() bool {
	select {
	case s.tier1Sem <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Server) releaseTier1() {
	<-s.tier1Sem
}

func (s *Server) mapApprovalError(err error, kind, resource, reqID string) (int, ExecuteResponse) {
	switch {
	case errors.Is(err, errConsoleDetached):
		_ = s.logBrokerEvent("request_ask_detached", kind, resource, reqID, "ask", false, err.Error())
		return http.StatusServiceUnavailable, ExecuteResponse{
			ExitCode:  1,
			Error:     fmt.Sprintf("approval required but no console is attached; run `warden console --session %s` in another terminal", s.ledger.sessionID),
			RequestID: reqID,
		}
	case errors.Is(err, errQueueFull):
		return http.StatusTooManyRequests, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	case errors.Is(err, errApprovalTimeout):
		_ = s.logBrokerEvent("request_ask_timeout", kind, resource, reqID, "ask", false, err.Error())
		return http.StatusGatewayTimeout, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	case errors.Is(err, errApprovalDenied):
		_ = s.logBrokerEvent("request_ask_denied", kind, resource, reqID, "ask", false, err.Error())
		return http.StatusForbidden, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		_ = s.logBrokerEvent("request_cancelled", kind, resource, reqID, "ask", false, err.Error())
		return 499, ExecuteResponse{ExitCode: 130, Error: err.Error(), RequestID: reqID}
	default:
		return http.StatusInternalServerError, ExecuteResponse{ExitCode: 1, Error: err.Error(), RequestID: reqID}
	}
}

func (s *Server) logBrokerEvent(action, kind, resource, reqID, riskTier string, allowed bool, reason string) error {
	sid := ""
	if s.ledger != nil {
		sid = s.ledger.sessionID
	}
	return s.cfg.Logger.Log(audit.Event{
		Type:      "broker",
		Action:    action,
		Kind:      kind,
		Resource:  resource,
		Allowed:   allowed,
		Reason:    reason,
		SessionID: sid,
		RequestID: reqID,
		RiskTier:  riskTier,
	})
}

func writeExecuteJSON(w http.ResponseWriter, status int, resp ExecuteResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func parseSandboxSocket(endpoint string) (network, address, token string, err error) {
	if strings.HasPrefix(endpoint, "tcp://") {
		u, parseErr := url.Parse(endpoint)
		if parseErr != nil || u.Host == "" || strings.Trim(u.Path, "/") == "" {
			return "", "", "", fmt.Errorf("invalid Warden session broker")
		}
		return "tcp", u.Host, strings.Trim(u.Path, "/"), nil
	}
	return "unix", endpoint, "", nil
}

// RequestProfile performs a legacy GET /profiles/<name> request from inside the sandbox.
func RequestProfile(endpoint, name string, out io.Writer) error {
	if name == "" || strings.ContainsAny(name, "/\\?#\r\n") {
		return fmt.Errorf("invalid profile name")
	}
	network, address, token, err := parseSandboxSocket(endpoint)
	if err != nil {
		return err
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "http://warden/profiles/"+url.PathEscape(name), nil)
	if err != nil {
		return fmt.Errorf("invalid profile request")
	}
	if token != "" {
		req.Header.Set("X-Warden-Agent-Session", token)
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("warden session broker unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("approved profile failed (HTTP %d)", res.StatusCode)
	}
	_, err = io.Copy(out, io.LimitReader(res.Body, MaxHTTPOutputBytes))
	return err
}

// Execute invokes synchronous POST /v1/execute against the sandbox-facing broker.
func Execute(ctx context.Context, endpoint string, execReq ExecuteRequest) (ExecuteResponse, error) {
	network, address, token, err := parseSandboxSocket(endpoint)
	if err != nil {
		return ExecuteResponse{ExitCode: 1, Error: err.Error()}, err
	}
	body, err := json.Marshal(execReq)
	if err != nil {
		return ExecuteResponse{ExitCode: 1, Error: err.Error()}, err
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(dctx, network, address)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://warden/v1/execute", bytes.NewReader(body))
	if err != nil {
		return ExecuteResponse{ExitCode: 1, Error: err.Error()}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Warden-Agent-Session", token)
	}
	res, err := client.Do(req)
	if err != nil {
		code := 1
		if errors.Is(ctx.Err(), context.Canceled) {
			code = 130
		}
		return ExecuteResponse{ExitCode: code, Error: fmt.Sprintf("warden session broker unavailable: %v", err)}, err
	}
	defer res.Body.Close()

	var resp ExecuteResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, MaxHTTPOutputBytes+64*1024)).Decode(&resp); err != nil {
		return ExecuteResponse{ExitCode: 1, Error: fmt.Sprintf("decode broker response (HTTP %d): %v", res.StatusCode, err)}, err
	}
	if res.StatusCode >= 400 && resp.ExitCode == 0 {
		resp.ExitCode = 1
	}
	if token != "" && resp.Error != "" {
		scrubbed, _ := scrubBytesMinLen([]byte(resp.Error), []string{token}, 1)
		resp.Error = string(scrubbed)
	}
	return resp, nil
}
