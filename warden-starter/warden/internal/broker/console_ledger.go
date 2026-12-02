package broker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/policy"
	"github.com/warden-sandbox/warden/internal/privatefile"
)

const (
	maxOperatorQueueDepth = 8
	maxUnixSunPathLen     = 104
)

var (
	errConsoleDetached = errors.New("no warden console attached")
	errQueueFull       = errors.New("broker approval queue is full")
	errApprovalTimeout = errors.New("approval timed out")
	errApprovalDenied  = errors.New("request denied by operator")

	otpCodePattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z-]{5,15}$`)
)

// OperatorFrame is one newline-delimited JSON event sent over GET /operator/v1/stream.
type OperatorFrame struct {
	Type             string   `json:"type"`
	PromptID         int      `json:"prompt_id"`
	RequestID        string   `json:"request_id"`
	Kind             string   `json:"kind,omitempty"`
	Recipe           string   `json:"recipe,omitempty"`
	Summary          string   `json:"summary,omitempty"`
	Registry         string   `json:"registry,omitempty"`
	TarballSHA512    string   `json:"tarball_sha512,omitempty"`
	TarballFiles     []string `json:"tarball_files,omitempty"`
	UnappliedChanges bool     `json:"unapplied_changes,omitempty"`
	CanonicalPath    string   `json:"canonical_path,omitempty"`
	Attempt          int      `json:"attempt,omitempty"`
	MaxAttempts      int      `json:"max_attempts,omitempty"`
	Message          string   `json:"message,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	ExpiresAt        string   `json:"expires_at,omitempty"`
}

// OperatorDecision is the JSON request body for POST /operator/v1/decide.
type OperatorDecision struct {
	PromptID int    `json:"prompt_id"`
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
	OTP      string `json:"otp,omitempty"`
}

// SessionMetadata is written atomically to <StateDir>/sessions/<id>.json.
type SessionMetadata struct {
	SessionID     string `json:"session_id"`
	PID           int    `json:"pid"`
	Workspace     string `json:"workspace"`
	StartedAt     string `json:"started_at"`
	Port          int    `json:"port,omitempty"`
	OperatorToken string `json:"operator_token,omitempty"`
}

type grantKey struct {
	Kind string
	Key  string
}

type promptState int

const (
	promptStatePending promptState = iota
	promptStateRunning
	promptStateAwaitingOTP
)

type decisionResult struct {
	decision string
	reason   string
}

type otpResult struct {
	otp    string
	denied bool
	reason string
	err    error
}

type pendingPrompt struct {
	id              int
	reqID           string
	state           promptState
	grantKey        grantKey
	disallowSession bool
	keepForOTP      bool
	frame           OperatorFrame
	respCh          chan decisionResult
	otpCh           chan otpResult
	cancelCh        chan error
}

type consoleLedger struct {
	sessionID       string
	stateDir        string
	sessionsDir     string
	sockPath        string
	metaPath        string
	operatorToken   string
	approvalTimeout time.Duration
	waitForConsole  time.Duration

	listener net.Listener
	server   *http.Server

	nextID atomic.Int64

	mu            sync.Mutex
	attached      bool
	streamCh      chan OperatorFrame
	streamDone    chan struct{}
	attachWaiters []chan struct{}
	pending       map[int]*pendingPrompt
	sessionGrants map[grantKey]bool
	closed        bool
}

func newSessionID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func newConsoleLedger(cfg Config) (*consoleLedger, error) {
	stateDir := cfg.StateDir
	if stateDir == "" {
		var err error
		stateDir, err = audit.StateDir()
		if err != nil {
			return nil, fmt.Errorf("resolve audit state dir: %w", err)
		}
	}
	sessionsDir := filepath.Join(stateDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create sessions dir: %w", err)
	}
	if err := privatefile.Protect(sessionsDir, true); err != nil {
		return nil, fmt.Errorf("protect sessions dir: %w", err)
	}

	sid, err := newSessionID()
	if err != nil {
		return nil, err
	}

	approvalTimeout := time.Duration(policy.DefaultBrokerApprovalTimeoutS) * time.Second
	if cfg.Broker != nil && cfg.Broker.ApprovalTimeoutS > 0 {
		approvalTimeout = time.Duration(cfg.Broker.ApprovalTimeoutS) * time.Second
	}

	l := &consoleLedger{
		sessionID:       sid,
		stateDir:        stateDir,
		sessionsDir:     sessionsDir,
		metaPath:        filepath.Join(sessionsDir, sid+".json"),
		approvalTimeout: approvalTimeout,
		waitForConsole:  cfg.WaitForConsole,
		pending:         make(map[int]*pendingPrompt),
		sessionGrants:   make(map[grantKey]bool),
	}

	meta := SessionMetadata{
		SessionID: sid,
		PID:       os.Getpid(),
		Workspace: cfg.Workspace,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if err := listenOperatorEndpoint(l, &meta); err != nil {
		return nil, err
	}

	if err := writeMetadataAtomic(l.metaPath, meta); err != nil {
		l.listener.Close()
		if l.sockPath != "" {
			_ = os.Remove(l.sockPath)
		}
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/operator/v1/stream", l.handleStream)
	mux.HandleFunc("/operator/v1/decide", l.handleDecide)
	l.server = &http.Server{
		Handler:           mux,
		ConnContext:       operatorConnContext,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = l.server.Serve(l.listener)
	}()
	return l, nil
}

func writeMetadataAtomic(path string, meta SessionMetadata) error {
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".session-*.tmp")
	if err != nil {
		return fmt.Errorf("create session metadata temp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := privatefile.Protect(tmpName, false); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (l *consoleLedger) nextRequestID() (int, string) {
	n := int(l.nextID.Add(1))
	return n, strconv.Itoa(n)
}

func (l *consoleLedger) hasSessionGrant(k grantKey) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sessionGrants[k]
}

func (l *consoleLedger) Close() error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	l.cancelAllPendingLocked("session closed")
	if l.streamDone != nil {
		close(l.streamDone)
		l.streamDone = nil
	}
	l.streamCh = nil
	l.attached = false
	l.notifyAttachWaitersLocked()
	l.mu.Unlock()

	var err error
	if l.server != nil {
		err = l.server.Close()
	} else if l.listener != nil {
		err = l.listener.Close()
	}
	if l.metaPath != "" {
		_ = os.Remove(l.metaPath)
	}
	if l.sockPath != "" {
		_ = os.Remove(l.sockPath)
	}
	return err
}

func (l *consoleLedger) notifyAttachWaitersLocked() {
	for _, ch := range l.attachWaiters {
		close(ch)
	}
	l.attachWaiters = nil
}

func (l *consoleLedger) handleStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := verifyOperatorRequest(r, l.operatorToken); err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		http.Error(w, "session closed", http.StatusGone)
		return
	}
	if l.attached {
		l.mu.Unlock()
		http.Error(w, "console already attached to this session", http.StatusConflict)
		return
	}
	ch := make(chan OperatorFrame, 64)
	done := make(chan struct{})
	l.attached = true
	l.streamCh = ch
	l.streamDone = done
	l.notifyAttachWaitersLocked()
	l.mu.Unlock()

	defer func() {
		l.mu.Lock()
		if l.streamDone == done {
			l.attached = false
			close(done)
			l.streamDone = nil
			l.streamCh = nil
			l.cancelAllPendingLocked("console disconnected")
		}
		l.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}

	enc := json.NewEncoder(w)
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case frame := <-ch:
			if err := enc.Encode(frame); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}
}

func (l *consoleLedger) handleDecide(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := verifyOperatorRequest(r, l.operatorToken); err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	var dec OperatorDecision
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&dec); err != nil {
		http.Error(w, "invalid decision JSON", http.StatusBadRequest)
		return
	}

	l.mu.Lock()
	p, ok := l.pending[dec.PromptID]
	if !ok {
		l.mu.Unlock()
		http.Error(w, "prompt not found", http.StatusNotFound)
		return
	}

	switch p.state {
	case promptStatePending:
		switch dec.Decision {
		case "allow_once":
			if p.keepForOTP {
				p.state = promptStateRunning
			} else {
				delete(l.pending, dec.PromptID)
			}
			l.mu.Unlock()
			p.respCh <- decisionResult{decision: "allow_once"}
		case "allow_session":
			if p.disallowSession {
				l.mu.Unlock()
				http.Error(w, "allow_session is disallowed for this request", http.StatusBadRequest)
				return
			}
			l.sessionGrants[p.grantKey] = true
			delete(l.pending, dec.PromptID)
			l.mu.Unlock()
			p.respCh <- decisionResult{decision: "allow_session"}
		case "deny":
			delete(l.pending, dec.PromptID)
			l.mu.Unlock()
			p.respCh <- decisionResult{decision: "deny", reason: dec.Reason}
		default:
			l.mu.Unlock()
			http.Error(w, "invalid decision for pending prompt", http.StatusBadRequest)
			return
		}
	case promptStateAwaitingOTP:
		switch dec.Decision {
		case "otp":
			if !otpCodePattern.MatchString(dec.OTP) {
				l.mu.Unlock()
				http.Error(w, "invalid OTP format", http.StatusBadRequest)
				return
			}
			p.state = promptStateRunning
			l.mu.Unlock()
			p.otpCh <- otpResult{otp: dec.OTP}
		case "deny":
			delete(l.pending, dec.PromptID)
			l.mu.Unlock()
			p.otpCh <- otpResult{denied: true, reason: dec.Reason}
		case "allow_once", "allow_session":
			l.mu.Unlock()
			http.Error(w, "prompt already approved and awaiting OTP", http.StatusConflict)
			return
		default:
			l.mu.Unlock()
			http.Error(w, "invalid decision for OTP prompt", http.StatusBadRequest)
			return
		}
	case promptStateRunning:
		l.mu.Unlock()
		http.Error(w, "prompt already decided", http.StatusConflict)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (l *consoleLedger) cancelAllPendingLocked(reason string) {
	for id, p := range l.pending {
		delete(l.pending, id)
		select {
		case p.cancelCh <- errConsoleDetached:
		default:
		}
		if p.frame.RequestID != "" {
			l.trySendFrameLocked(OperatorFrame{
				Type:      "cancelled",
				PromptID:  id,
				RequestID: p.frame.RequestID,
				Reason:    reason,
			})
		}
	}
}

func (l *consoleLedger) trySendFrameLocked(frame OperatorFrame) bool {
	if !l.attached || l.streamCh == nil {
		return false
	}
	select {
	case l.streamCh <- frame:
		return true
	default:
		return false
	}
}

func (l *consoleLedger) waitForAttachment(ctx context.Context) error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return errConsoleDetached
	}
	if l.attached {
		l.mu.Unlock()
		return nil
	}
	if l.waitForConsole <= 0 {
		l.mu.Unlock()
		return errConsoleDetached
	}
	ch := make(chan struct{})
	l.attachWaiters = append(l.attachWaiters, ch)
	l.mu.Unlock()

	timer := time.NewTimer(l.waitForConsole)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errConsoleDetached
	case <-ch:
		l.mu.Lock()
		ok := l.attached && !l.closed
		l.mu.Unlock()
		if !ok {
			return errConsoleDetached
		}
		return nil
	}
}

func (l *consoleLedger) askApproval(
	ctx context.Context,
	promptID int,
	reqID string,
	key grantKey,
	disallowSession bool,
	keepForOTP bool,
	frame OperatorFrame,
) (decisionResult, error) {
	if err := l.waitForAttachment(ctx); err != nil {
		return decisionResult{}, err
	}

	l.mu.Lock()
	if l.closed || !l.attached {
		l.mu.Unlock()
		return decisionResult{}, errConsoleDetached
	}
	activeQueued := 0
	for _, existing := range l.pending {
		if existing.state != promptStateRunning {
			activeQueued++
		}
	}
	if activeQueued >= maxOperatorQueueDepth {
		l.mu.Unlock()
		return decisionResult{}, errQueueFull
	}
	expiresAt := time.Now().Add(l.approvalTimeout).UTC().Format(time.RFC3339)
	frame.Type = "prompt"
	frame.PromptID = promptID
	frame.RequestID = reqID
	frame.ExpiresAt = expiresAt

	p := &pendingPrompt{
		id:              promptID,
		reqID:           reqID,
		state:           promptStatePending,
		grantKey:        key,
		disallowSession: disallowSession,
		keepForOTP:      keepForOTP,
		frame:           frame,
		respCh:          make(chan decisionResult, 1),
		otpCh:           make(chan otpResult, 1),
		cancelCh:        make(chan error, 1),
	}
	l.pending[promptID] = p
	if !l.trySendFrameLocked(frame) {
		delete(l.pending, promptID)
		l.mu.Unlock()
		return decisionResult{}, errConsoleDetached
	}
	l.mu.Unlock()

	timer := time.NewTimer(l.approvalTimeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		l.mu.Lock()
		if cur, ok := l.pending[promptID]; ok && cur == p {
			delete(l.pending, promptID)
			l.trySendFrameLocked(OperatorFrame{
				Type:      "cancelled",
				PromptID:  promptID,
				RequestID: reqID,
				Reason:    "caller cancelled",
			})
		}
		l.mu.Unlock()
		return decisionResult{}, ctx.Err()
	case <-timer.C:
		l.mu.Lock()
		if cur, ok := l.pending[promptID]; ok && cur == p {
			delete(l.pending, promptID)
			l.trySendFrameLocked(OperatorFrame{
				Type:      "expired",
				PromptID:  promptID,
				RequestID: reqID,
			})
		}
		l.mu.Unlock()
		return decisionResult{}, errApprovalTimeout
	case err := <-p.cancelCh:
		return decisionResult{}, err
	case res := <-p.respCh:
		if res.decision == "deny" {
			return res, errApprovalDenied
		}
		return res, nil
	}
}

func (l *consoleLedger) finishPrompt(promptID int) {
	l.mu.Lock()
	delete(l.pending, promptID)
	l.mu.Unlock()
}

func (l *consoleLedger) requestOTP(ctx context.Context, promptID int, reqID, recipe string, attempt, maxAttempts int, message string) (string, error) {
	l.mu.Lock()
	p, ok := l.pending[promptID]
	if !ok || l.closed || !l.attached {
		l.mu.Unlock()
		return "", errConsoleDetached
	}
	p.state = promptStateAwaitingOTP
	frame := OperatorFrame{
		Type:        "otp_prompt",
		PromptID:    promptID,
		RequestID:   reqID,
		Recipe:      recipe,
		Attempt:     attempt,
		MaxAttempts: maxAttempts,
		Message:     message,
		ExpiresAt:   time.Now().Add(l.approvalTimeout).UTC().Format(time.RFC3339),
	}
	if !l.trySendFrameLocked(frame) {
		delete(l.pending, promptID)
		l.mu.Unlock()
		return "", errConsoleDetached
	}
	l.mu.Unlock()

	timer := time.NewTimer(l.approvalTimeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		l.mu.Lock()
		delete(l.pending, promptID)
		l.trySendFrameLocked(OperatorFrame{
			Type:      "cancelled",
			PromptID:  promptID,
			RequestID: reqID,
			Reason:    "caller cancelled",
		})
		l.mu.Unlock()
		return "", ctx.Err()
	case <-timer.C:
		l.mu.Lock()
		delete(l.pending, promptID)
		l.trySendFrameLocked(OperatorFrame{
			Type:      "expired",
			PromptID:  promptID,
			RequestID: reqID,
		})
		l.mu.Unlock()
		return "", errApprovalTimeout
	case err := <-p.cancelCh:
		return "", err
	case res := <-p.otpCh:
		if res.err != nil {
			return "", res.err
		}
		if res.denied {
			return "", fmt.Errorf("%w: %s", errApprovalDenied, res.reason)
		}
		return res.otp, nil
	}
}

func canonicalGrantHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
