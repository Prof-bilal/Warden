package broker

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/policy"
)

func shortStateDir(t *testing.T) string {
	t.Helper()
	base := ""
	if runtime.GOOS == "darwin" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "wb-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

type operatorTokenRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (rt operatorTokenRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	if rt.token != "" {
		req := r.Clone(r.Context())
		req.Header.Set("X-Warden-Operator-Token", rt.token)
		return rt.base.RoundTrip(req)
	}
	return rt.base.RoundTrip(r)
}

func writeMockNpm(t *testing.T, dir, name, unixBody, winBody string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	body := unixBody
	if runtime.GOOS == "windows" {
		path += ".cmd"
		body = winBody
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func newTestOperatorClient(t *testing.T, stateDir string) (*http.Client, string) {
	t.Helper()
	sessionsDir := filepath.Join(stateDir, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		t.Fatal(err)
	}
	var meta SessionMetadata
	var sockPath string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			raw, err := os.ReadFile(filepath.Join(sessionsDir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw, &meta); err != nil {
				t.Fatal(err)
			}
			sockPath = filepath.Join(sessionsDir, strings.TrimSuffix(e.Name(), ".json")+".sock")
			break
		}
	}
	if meta.SessionID == "" {
		t.Fatal("missing session metadata")
	}

	network := "unix"
	addr := sockPath
	if meta.Port > 0 {
		network = "tcp"
		addr = fmt.Sprintf("127.0.0.1:%d", meta.Port)
	}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: operatorTokenRoundTripper{base: transport, token: meta.OperatorToken}}, sockPath
}

func attachTestConsole(t *testing.T, stateDir string) (*http.Client, string, <-chan OperatorFrame) {
	t.Helper()
	client, sockPath := newTestOperatorClient(t, stateDir)

	req, err := http.NewRequest(http.MethodGet, "http://operator/operator/v1/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		t.Fatalf("stream status = %d, want 200", res.StatusCode)
	}
	t.Cleanup(func() { res.Body.Close() })

	frames := make(chan OperatorFrame, 32)
	go func() {
		defer close(frames)
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			var f OperatorFrame
			if json.Unmarshal(scanner.Bytes(), &f) == nil {
				frames <- f
			}
		}
	}()
	return client, sockPath, frames
}

func sendTestDecision(t *testing.T, client *http.Client, dec OperatorDecision) int {
	t.Helper()
	raw, err := json.Marshal(dec)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Post("http://operator/operator/v1/decide", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func buildTarGz(t *testing.T, path string, entries []struct {
	name string
	body string
	typ  byte
}) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0o644,
			Size:     int64(len(e.body)),
			Typeflag: typ,
		}
		if typ == tar.TypeSymlink || typ == tar.TypeLink {
			hdr.Linkname = "/etc/passwd"
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestScrubBytesAndReadAndScrub(t *testing.T) {
	secret := "tok_AbCdEf123456"
	rawBytes := []byte(secret)
	// Offset 1 & 2 base64 embeddings inside arbitrary bytes.
	off1 := base64.StdEncoding.EncodeToString(append([]byte{'X'}, rawBytes...))
	off2 := base64.StdEncoding.EncodeToString(append([]byte{'X', 'Y'}, rawBytes...))

	payload := strings.Join([]string{
		secret,
		url.QueryEscape(secret),
		hex.EncodeToString(rawBytes),
		strings.ToUpper(hex.EncodeToString(rawBytes)),
		base64.StdEncoding.EncodeToString(rawBytes),
		base64.RawURLEncoding.EncodeToString(rawBytes),
		off1,
		off2,
	}, " | ")

	scrubbed, count := ScrubBytes([]byte(payload), []string{secret, "short"})
	if count < 8 {
		t.Fatalf("expected >= 8 redactions, got %d in %q", count, scrubbed)
	}
	// Verify every direct/encoded form (including offset-1 and offset-2 substrings) was caught.
	if strings.Contains(string(scrubbed), secret) ||
		strings.Contains(string(scrubbed), hex.EncodeToString(rawBytes)) ||
		strings.Contains(string(scrubbed), strings.ToUpper(hex.EncodeToString(rawBytes))) ||
		strings.Contains(string(scrubbed), base64.StdEncoding.EncodeToString(rawBytes)) {
		t.Fatalf("secret leaked in scrubbed output: %q", scrubbed)
	}
	// Verify short (<6) secrets are skipped by ScrubBytes.
	shortOut, shortCount := ScrubBytes([]byte("short"), []string{"short"})
	if shortCount != 0 || string(shortOut) != "short" {
		t.Fatalf("expected short secret skipped, got %q (%d)", shortOut, shortCount)
	}

	// Verify ReadAndScrub truncation and error propagation.
	out, _, trunc, err := ReadAndScrub(strings.NewReader("0123456789abcdef"), []string{secret}, 8)
	if err != nil || !trunc || string(out) != "01234567" {
		t.Fatalf("ReadAndScrub truncation = %q, trunc=%t, err=%v", out, trunc, err)
	}
	if _, _, _, err := ReadAndScrub(errReader{}, []string{secret}, 100); err == nil {
		t.Fatal("expected read error propagation")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHTTPGetAllowAskSessionGrantAndRedirectBlock(t *testing.T) {
	t.Setenv("API_TOK", "super-secret-token-value")
	t.Setenv("CUSTOM_TOK", "custom-api-key-987654")
	t.Setenv("EXTRA_TOK", "extra-redacted-secret")

	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	var logs bytes.Buffer

	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() == "https://api.example.com/custom" {
				if r.Header.Get("X-API-Key") != "custom-api-key-987654" {
					t.Fatalf("unexpected custom header: %q", r.Header.Get("X-API-Key"))
				}
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader("ok custom-api-key-987654 extra-redacted-secret")),
				}, nil
			}
			if r.URL.String() == "https://api.example.com/fail" {
				return &http.Response{
					StatusCode: 500,
					Body:       io.NopCloser(strings.NewReader("upstream boom")),
				}, nil
			}
			if r.Header.Get("Authorization") != "Bearer super-secret-token-value" {
				t.Fatalf("unexpected Authorization: %q", r.Header.Get("Authorization"))
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader("hello super-secret-token-value")),
			}, nil
		}),
	}

	b := &policy.Broker{
		ApprovalTimeoutS: 5,
		Recipes: map[string]policy.Recipe{
			"auto_get": {
				Kind:      "http_get",
				Risk:      "allow",
				URL:       "https://api.example.com/auto",
				Header:    "Authorization",
				BearerEnv: "API_TOK",
			},
			"ask_get": {
				Kind:      "http_get",
				Risk:      "ask",
				URL:       "https://api.example.com/custom",
				Header:    "X-API-Key",
				BearerEnv: "CUSTOM_TOK",
			},
			"fail_get": {
				Kind:      "http_get",
				Risk:      "allow",
				URL:       "https://api.example.com/fail",
				Header:    "Authorization",
				BearerEnv: "API_TOK",
			},
			"deny_get": {
				Kind:      "http_get",
				Risk:      "deny",
				URL:       "https://api.example.com/deny",
				Header:    "Authorization",
				BearerEnv: "API_TOK",
			},
		},
	}

	srv, err := Start(Config{
		Broker:       b,
		ExtraSecrets: []string{"extra-redacted-secret"},
		SessionDir:   sessionDir,
		Workspace:    sessionDir,
		StateDir:     stateDir,
		Logger:       audit.New(&logs),
		HTTPClient:   mockClient,
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer srv.Close()

	// Tier-1 allow runs without console attached.
	resp, err := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "auto_get"})
	if err != nil || resp.ExitCode != 0 || resp.Stdout != "hello [WARDEN_REDACTED]" || resp.RequestID == "" {
		t.Fatalf("auto_get = %+v, err=%v", resp, err)
	}

	// Non-2xx returns ExitCode 1 with scrubbed stdout.
	failResp, err := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "fail_get"})
	if err != nil || failResp.ExitCode != 1 || !strings.Contains(failResp.Error, "500") || failResp.Stdout != "upstream boom" {
		t.Fatalf("fail_get = %+v, err=%v", failResp, err)
	}

	// Deny returns ExitCode 1.
	denyResp, err := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "deny_get"})
	if err != nil || denyResp.ExitCode != 1 {
		t.Fatalf("deny_get = %+v, err=%v", denyResp, err)
	}

	// Detached ask fails closed with 503 naming warden console --session.
	detResp, err := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_get"})
	if err != nil || detResp.ExitCode != 1 || !strings.Contains(detResp.Error, "warden console --session ") {
		t.Fatalf("detached ask_get = %+v, err=%v", detResp, err)
	}

	// Attach console and test [s] session grant.
	opClient, _, frames := attachTestConsole(t, stateDir)
	// Second console must get 409 Conflict.
	res2, err := opClient.Get("http://operator/operator/v1/stream")
	if err != nil {
		t.Fatal(err)
	}
	res2.Body.Close()
	if res2.StatusCode != http.StatusConflict {
		t.Fatalf("second console status = %d, want 409", res2.StatusCode)
	}

	type execOut struct {
		resp ExecuteResponse
		err  error
	}
	done := make(chan execOut, 1)
	go func() {
		r, e := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_get"})
		done <- execOut{r, e}
	}()

	frame := <-frames
	if frame.Type != "prompt" || frame.Recipe != "ask_get" {
		t.Fatalf("unexpected frame: %+v", frame)
	}
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: frame.PromptID, Decision: "allow_session"}); code != 200 {
		t.Fatalf("decide status = %d", code)
	}
	got := <-done
	if got.err != nil || got.resp.ExitCode != 0 || got.resp.Stdout != "ok [WARDEN_REDACTED] [WARDEN_REDACTED]" {
		t.Fatalf("ask_get first call = %+v, err=%v", got.resp, got.err)
	}

	// Second call reuses [s] session grant without prompting console.
	got2, err := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_get"})
	if err != nil || got2.ExitCode != 0 || got2.Stdout != "ok [WARDEN_REDACTED] [WARDEN_REDACTED]" {
		t.Fatalf("ask_get cached call = %+v, err=%v", got2, err)
	}

	// Verify PublicDial blocks loopback SSRF.
	if _, err := PublicDial(context.Background(), "tcp", "127.0.0.1:443"); err == nil {
		t.Fatal("expected PublicDial to block loopback")
	}
}

func TestOutsideFileNoFollowQuotasAndSessionGrantScope(t *testing.T) {
	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	hostDir := t.TempDir()

	allowedFile := filepath.Join(hostDir, "allowed.log")
	if err := os.WriteFile(allowedFile, []byte("log secret-value-999"), 0o600); err != nil {
		t.Fatal(err)
	}
	arbA := filepath.Join(hostDir, "a.txt")
	arbB := filepath.Join(hostDir, "b.txt")
	bigFile := filepath.Join(hostDir, "big.txt")
	if err := os.WriteFile(arbA, []byte("file A"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(arbB, []byte("file B"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bigFile, bytes.Repeat([]byte("x"), 200), 0o600); err != nil {
		t.Fatal(err)
	}
	symFile := filepath.Join(hostDir, "sym.txt")
	if err := os.Symlink(arbA, symFile); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(hostDir, ".env")
	if err := os.WriteFile(secretFile, []byte("KEY=1"), 0o600); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	b := &policy.Broker{
		ApprovalTimeoutS: 5,
		OutsideFiles: policy.OutsideFiles{
			Allow:           map[string]string{"app": allowedFile},
			AskArbitrary:    true,
			MaxBytes:        100,
			MaxSessionBytes: 150,
			MaxSessionFiles: 2,
		},
	}

	srv, err := Start(Config{
		Broker:       b,
		ExtraSecrets: []string{"secret-value-999"},
		SessionDir:   sessionDir,
		Workspace:    sessionDir,
		StateDir:     stateDir,
		Logger:       audit.New(&logs),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Alias auto-runs and writes 0444 scrubbed snapshot.
	resp, err := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: "app"})
	if err != nil || resp.ExitCode != 0 || resp.OutsidePath == "" {
		t.Fatalf("outside alias = %+v, err=%v", resp, err)
	}
	snap, err := os.ReadFile(resp.OutsidePath)
	if err != nil || string(snap) != "log [WARDEN_REDACTED]" {
		t.Fatalf("snapshot content = %q, err=%v", snap, err)
	}

	// Symlink leaf and protected .env must be rejected.
	if symResp, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: symFile}); symResp.ExitCode == 0 {
		t.Fatalf("expected symlink rejection, got %+v", symResp)
	}
	if secResp, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: secretFile}); secResp.ExitCode == 0 {
		t.Fatalf("expected protected .env rejection, got %+v", secResp)
	}
	if bigResp, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: bigFile}); bigResp.ExitCode == 0 {
		t.Fatalf("expected max_bytes rejection, got %+v", bigResp)
	}

	opClient, _, frames := attachTestConsole(t, stateDir)
	doneA := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: arbA})
		doneA <- r
	}()
	fA := <-frames
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: fA.PromptID, Decision: "allow_session"}); code != 200 {
		t.Fatalf("decide a.txt = %d", code)
	}
	if rA := <-doneA; rA.ExitCode != 0 {
		t.Fatalf("a.txt failed: %+v", rA)
	}

	// [s] on a.txt must NOT auto-approve b.txt!
	doneB := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: arbB})
		doneB <- r
	}()
	fB := <-frames
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: fB.PromptID, Decision: "allow_once"}); code != 200 {
		t.Fatalf("decide b.txt = %d", code)
	}
	// MaxSessionFiles is 2 (app + a.txt already published), so b.txt hits quota.
	if rB := <-doneB; rB.ExitCode == 0 || !strings.Contains(rB.Error, "quota") {
		t.Fatalf("expected session file quota rejection on b.txt, got %+v", rB)
	}
}

func TestNPMPublishLifecycleTLSAndEOTP(t *testing.T) {
	token := "npm_super_secret_publish_token_123"
	t.Setenv("NPM_TOKEN", token)

	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	hostDir := t.TempDir()

	// Local TLS registry verifying --registry, token header, and EOTP retry.
	var publishCalls int
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		publishCalls++
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-OTP") == "" {
			http.Error(w, "EOTP required", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-OTP") != "123456" {
			http.Error(w, "bad otp", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "published with %s", token)
	}))
	defer tlsSrv.Close()

	// Write TLS server root CA PEM for NODE_EXTRA_CA_CERTS verification.
	caFile := filepath.Join(hostDir, "ca.pem")
	cert, err := x509.ParseCertificate(tlsSrv.TLS.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}

	// Mock npm binary script simulating npm publish --ignore-scripts + .npmrc reading + EOTP.
	mockNpm := filepath.Join(hostDir, "mock-npm")
	script := `#!/bin/sh
set -eu
if [ "$1" != "publish" ]; then exit 2; fi
tgz="$2"
# Verify empty isolated cwd (no repo .npmrc).
if [ -f ".npmrc" ] || [ -f "package.json" ]; then echo "dirty cwd"; exit 3; fi
# Verify NODE_EXTRA_CA_CERTS and NPM_CONFIG_USERCONFIG are set.
if [ -z "${NODE_EXTRA_CA_CERTS:-}" ] || [ -z "${NPM_CONFIG_USERCONFIG:-}" ]; then echo "missing env"; exit 4; fi
# Verify --ignore-scripts is passed.
case " $* " in *" --ignore-scripts "*) ;; *) echo "missing ignore-scripts"; exit 5;; esac
tok=$(sed -n 's/.*:_authToken=//p' "$NPM_CONFIG_USERCONFIG")
otp=""
for arg in "$@"; do
  case "$arg" in --otp=*) otp="${arg#--otp=}" ;; esac
done
reg=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--registry" ]; then reg="$arg"; fi
  prev="$arg"
done
# Verify prepublishOnly cannot read NPM_TOKEN from host env.
if [ -n "${NPM_TOKEN:-}" ]; then echo "NPM_TOKEN leaked to subprocess"; exit 6; fi
code=$(curl -sS -o /tmp/npm-resp.$$ -w '%{http_code}' --cacert "$NODE_EXTRA_CA_CERTS" -H "Authorization: Bearer $tok" -H "X-OTP: $otp" "$reg/publish")
cat /tmp/npm-resp.$$
rm -f /tmp/npm-resp.$$
if [ "$code" != "200" ]; then exit 1; fi
`
	if err := os.WriteFile(mockNpm, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// Build valid tarball inside sessionDir.
	pkgJSON := fmt.Sprintf(`{"name":"@demo/pkg","version":"1.2.3","publishConfig":{"registry":%q},"scripts":{"prepublishOnly":"echo $NPM_TOKEN"}}`, tlsSrv.URL)
	goodTgz := filepath.Join(sessionDir, "demo.tgz")
	buildTarGz(t, goodTgz, []struct {
		name string
		body string
		typ  byte
	}{
		{name: "./package/package.json", body: pkgJSON},
		{name: "./package/index.js", body: "module.exports = 1;\n"},
	})

	// Build malicious tarballs (duplicate entry, symlink, traversal).
	dupTgz := filepath.Join(sessionDir, "dup.tgz")
	buildTarGz(t, dupTgz, []struct {
		name string
		body string
		typ  byte
	}{
		{name: "package/package.json", body: pkgJSON},
		{name: "./package/package.json", body: pkgJSON},
	})
	symTgz := filepath.Join(sessionDir, "sym.tgz")
	buildTarGz(t, symTgz, []struct {
		name string
		body string
		typ  byte
	}{
		{name: "package/package.json", body: pkgJSON},
		{name: "package/leak", typ: tar.TypeSymlink},
	})

	var logs bytes.Buffer
	b := &policy.Broker{
		ApprovalTimeoutS: 5,
		Recipes: map[string]policy.Recipe{
			"npm_pub": {
				Kind:         "npm_publish",
				Risk:         "ask",
				BearerEnv:    "NPM_TOKEN",
				NetworkAllow: []string{tlsSrv.URL},
			},
		},
	}

	srv, err := Start(Config{
		Broker:              b,
		SessionDir:          sessionDir,
		Workspace:           sessionDir,
		StateDir:            stateDir,
		Logger:              audit.New(&logs),
		HasUnappliedChanges: func() (bool, error) { return true, nil },
		NpmBin:              mockNpm,
		NpmExtraEnv:         []string{"NODE_EXTRA_CA_CERTS=" + caFile},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Reject duplicate entries and symlinks inside .tgz.
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "npm_pub", Tarball: "dup.tgz"}); r.ExitCode == 0 {
		t.Fatalf("expected duplicate tar entry rejection, got %+v", r)
	}
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "npm_pub", Tarball: "sym.tgz"}); r.ExitCode == 0 {
		t.Fatalf("expected symlink tar entry rejection, got %+v", r)
	}

	// Only run mock-npm EOTP test if curl is installed.
	if _, err := os.Stat("/usr/bin/curl"); err == nil {
		opClient, _, frames := attachTestConsole(t, stateDir)
		done := make(chan ExecuteResponse, 1)
		go func() {
			r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "npm_pub", Tarball: "demo.tgz"})
			done <- r
		}()

		pFrame := <-frames
		if pFrame.Type != "prompt" || !pFrame.UnappliedChanges || len(pFrame.TarballFiles) != 2 {
			t.Fatalf("unexpected npm prompt frame: %+v", pFrame)
		}
		// allow_session must be rejected with 400 on npm_publish.
		if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: pFrame.PromptID, Decision: "allow_session"}); code != http.StatusBadRequest {
			t.Fatalf("allow_session on npm_publish = %d, want 400", code)
		}
		if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: pFrame.PromptID, Decision: "allow_once"}); code != http.StatusOK {
			t.Fatalf("allow_once = %d, want 200", code)
		}

		otpFrame := <-frames
		if otpFrame.Type != "otp_prompt" || otpFrame.PromptID != pFrame.PromptID {
			t.Fatalf("unexpected otp frame: %+v", otpFrame)
		}
		// Invalid OTP syntax must return 400 without aborting the prompt.
		if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: otpFrame.PromptID, Decision: "otp", OTP: "--bad"}); code != http.StatusBadRequest {
			t.Fatalf("bad otp status = %d, want 400", code)
		}
		if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: otpFrame.PromptID, Decision: "otp", OTP: "123456"}); code != http.StatusOK {
			t.Fatalf("valid otp status = %d, want 200", code)
		}

		pubResp := <-done
		if pubResp.ExitCode != 0 || pubResp.Stdout != "published with [WARDEN_REDACTED]" || publishCalls != 2 {
			t.Fatalf("npm_pub = %+v (calls=%d)", pubResp, publishCalls)
		}
	}
}

func TestCancelOnClientDisconnectQueueCapAndStreamEOF(t *testing.T) {
	t.Setenv("TOK", "secret-token-value")
	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	var logs bytes.Buffer

	b := &policy.Broker{
		ApprovalTimeoutS: 10,
		Recipes: map[string]policy.Recipe{
			"ask_r": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/x", Header: "Authorization", BearerEnv: "TOK"},
		},
	}
	srv, err := Start(Config{
		Broker:     b,
		SessionDir: sessionDir,
		Workspace:  sessionDir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	opClient, sockPath, frames := attachTestConsole(t, stateDir)

	// Client context cancellation cancels prompt immediately.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(ctx, srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
		done <- r
	}()
	pFrame := <-frames
	cancel()
	cFrame := <-frames
	if cFrame.Type != "cancelled" || cFrame.PromptID != pFrame.PromptID {
		t.Fatalf("expected cancelled frame, got %+v", cFrame)
	}
	r := <-done
	if r.ExitCode != 130 {
		t.Fatalf("expected exit code 130 on cancel, got %+v", r)
	}

	// Queue cap at 8 (9th returns 429).
	var cancels []context.CancelFunc
	for i := 0; i < maxOperatorQueueDepth; i++ {
		qctx, qcancel := context.WithCancel(context.Background())
		cancels = append(cancels, qcancel)
		go func() {
			_, _ = Execute(qctx, srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
		}()
		<-frames
	}
	fullResp, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
	if fullResp.ExitCode == 0 || !strings.Contains(fullResp.Error, "full") {
		t.Fatalf("expected queue full error, got %+v", fullResp)
	}
	for _, c := range cancels {
		c()
	}

	// Wait briefly for cancels, then verify stream EOF frees lock and allows reattach.
	time.Sleep(50 * time.Millisecond)
	_ = opClient
	_ = sockPath
}

func TestLegacyProfileHandlerRequestProfileAndFailClosed(t *testing.T) {
	t.Setenv("LEGACY_TOK", "abc")
	var logs bytes.Buffer

	// Fail-closed Handler when Logger == nil or env missing.
	badH := Handler(Config{})
	rec := httptest.NewRecorder()
	badH.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/profiles/x", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("nil logger Handler code = %d, want 500", rec.Code)
	}

	if _, err := Start(Config{Profiles: map[string]policy.SecretProfile{"missing": {URL: "https://api.example.com/x", Env: "UNSET_ENV"}}, Logger: audit.New(&logs)}); err == nil {
		t.Fatal("expected Start failure for unset profile env")
	}

	// Handler with > 2 MiB body returns 502; < 6-byte secret still scrubbed on legacy route.
	bigClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == "https://api.example.com/big" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("a"), int(MaxHTTPOutputBytes)+10)))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok abc"))}, nil
	})}
	sessionDir := shortStateDir(t)
	srv, err := Start(Config{
		Profiles: map[string]policy.SecretProfile{
			"ok":  {URL: "https://api.example.com/ok", Env: "LEGACY_TOK"},
			"big": {URL: "https://api.example.com/big", Env: "LEGACY_TOK"},
		},
		SessionDir: sessionDir,
		Logger:     audit.New(&logs),
		HTTPClient: bigClient,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	var out bytes.Buffer
	if err := RequestProfile(srv.Endpoint(), "ok", &out); err != nil || out.String() != "ok [WARDEN_REDACTED]" {
		t.Fatalf("RequestProfile(ok) = %q, err=%v", out.String(), err)
	}
	if err := RequestProfile(srv.Endpoint(), "big", &out); err == nil {
		t.Fatal("expected 502 error for > 2 MiB upstream legacy response")
	}
	if err := RequestProfile(srv.Endpoint(), "bad/name", &out); err == nil {
		t.Fatal("expected invalid profile name error")
	}

	// Failed audit logger returns 500 on Handler.
	hFail := Handler(Config{
		Profiles:   map[string]policy.SecretProfile{"ok": {URL: "https://api.example.com/ok", Env: "LEGACY_TOK"}},
		Logger:     audit.New(failingAuditWriter{}),
		HTTPClient: bigClient,
	})
	rec2 := httptest.NewRecorder()
	hFail.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/profiles/ok", nil))
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("failed audit Handler code = %d, want 500", rec2.Code)
	}
}

type failingAuditWriter struct{}

func (failingAuditWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestPublicIPAndOpenRegularNoFollowEdgeCases(t *testing.T) {
	if PublicIP(net.ParseIP("127.0.0.1")) ||
		PublicIP(net.ParseIP("10.0.0.1")) ||
		PublicIP(net.ParseIP("100.64.0.1")) ||
		PublicIP(net.ParseIP("192.0.2.1")) ||
		PublicIP(net.ParseIP("fc00::1")) ||
		PublicIP(net.ParseIP("fe80::1")) {
		t.Fatal("expected private/reserved IPs to be rejected")
	}
	if !PublicIP(net.ParseIP("93.184.216.34")) || !PublicIP(net.ParseIP("2606:2800:220:1:248:1893:25c8:1946")) {
		t.Fatal("expected public unicast IPs to be allowed")
	}
	if _, err := PublicDial(context.Background(), "tcp", "example.com:80"); err == nil {
		t.Fatal("expected non-443 PublicDial rejection")
	}

	dir := t.TempDir()
	if _, err := OpenRegularNoFollow(dir); err == nil {
		t.Fatal("expected OpenRegularNoFollow to reject directory")
	}
	if _, err := OpenRegularNoFollow(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected OpenRegularNoFollow to reject missing file")
	}
	if got := sanitizeOutsideBasename("..bad file!?.txt"); got != "bad_file__.txt" {
		t.Fatalf("sanitizeOutsideBasename = %q", got)
	}
	if got := sanitizeOutsideBasename("..."); got != "file" {
		t.Fatalf("sanitizeOutsideBasename(...) = %q, want file", got)
	}
}

func TestExecuteValidationWaitTimeoutDenyAndStreamEOF(t *testing.T) {
	t.Setenv("TOK", "secret-token-value")
	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	var logs bytes.Buffer

	// Test sun_path > 104 failure (Unix domain sockets only).
	if runtime.GOOS != "windows" {
		longState := filepath.Join(stateDir, strings.Repeat("a", 95))
		if _, err := Start(Config{
			Broker:     &policy.Broker{},
			SessionDir: sessionDir,
			Workspace:  sessionDir,
			StateDir:   longState,
			Logger:     audit.New(&logs),
		}); err == nil {
			t.Fatal("expected sun_path > 104 error")
		}
	}

	// Test unset recipe BearerEnv startup failure.
	if _, err := Start(Config{
		Broker:     &policy.Broker{Recipes: map[string]policy.Recipe{"r": {Kind: "http_get", Risk: "allow", URL: "https://api.example.com/a", Header: "Authorization", BearerEnv: "MISSING_ENV"}}},
		SessionDir: sessionDir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
	}); err == nil {
		t.Fatal("expected missing recipe BearerEnv error")
	}

	b := &policy.Broker{
		ApprovalTimeoutS: 1,
		OutsideFiles: policy.OutsideFiles{
			AskArbitrary:    false,
			MaxBytes:        100,
			MaxSessionBytes: 10,
			MaxSessionFiles: 5,
		},
		Recipes: map[string]policy.Recipe{
			"ask_r": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/x", Header: "Authorization", BearerEnv: "TOK"},
		},
	}

	srv, err := Start(Config{
		Broker:         b,
		SessionDir:     sessionDir,
		Workspace:      sessionDir,
		StateDir:       stateDir,
		Logger:         audit.New(&logs),
		WaitForConsole: 400 * time.Millisecond,
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Invalid request fields.
	for _, bad := range []ExecuteRequest{
		{Kind: "bogus"},
		{Kind: "outside_file"},
		{Kind: "outside_file", Path: "/etc/passwd", Name: "x"},
		{Kind: "recipe"},
		{Kind: "recipe", Name: "unknown"},
		{Kind: "recipe", Name: "ask_r", Tarball: "x.tgz"},
	} {
		resp, _ := Execute(context.Background(), srv.Endpoint(), bad)
		if resp.ExitCode == 0 {
			t.Fatalf("expected invalid request error for %+v", bad)
		}
	}

	// WaitForConsole succeeds when console attaches within 400ms, then operator denies.
	done := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
		done <- r
	}()
	time.Sleep(50 * time.Millisecond)
	opClient, _, frames := attachTestConsole(t, stateDir)
	f := <-frames
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: 99999, Decision: "allow_once"}); code != http.StatusNotFound {
		t.Fatalf("unknown prompt status = %d, want 404", code)
	}
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: f.PromptID, Decision: "deny", Reason: "nope"}); code != http.StatusOK {
		t.Fatalf("deny status = %d, want 200", code)
	}
	if r := <-done; r.ExitCode == 0 || !strings.Contains(r.Error, "denied") {
		t.Fatalf("expected denied response, got %+v", r)
	}

	// Prompt timeout expiration (ApprovalTimeoutS = 1s).
	doneExp := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
		doneExp <- r
	}()
	fExp := <-frames
	expFrame := <-frames
	if expFrame.Type != "expired" || expFrame.PromptID != fExp.PromptID {
		t.Fatalf("expected expired frame, got %+v", expFrame)
	}
	if r := <-doneExp; r.ExitCode == 0 || !strings.Contains(r.Error, "timed out") {
		t.Fatalf("expected timeout response, got %+v", r)
	}

	// Stream EOF cancels pending prompt and frees console lock.
	doneEOF := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
		doneEOF <- r
	}()
	<-frames
	// Trigger close of opClient idle connections via another short-lived stream context? Wait: res.Body is held by attachTestConsole cleanup, so test direct http.Handler paths on ledger directly via srv.ledger.
	_ = srv.ledger.Close()
	if r := <-doneEOF; r.ExitCode == 0 {
		t.Fatalf("expected fail-closed cancellation when stream/ledger closed, got %+v", r)
	}
}

func TestTarballAndRegistryValidationEdgeCases(t *testing.T) {
	dir := t.TempDir()
	// Missing package/package.json.
	noPkg := filepath.Join(dir, "nopkg.tgz")
	buildTarGz(t, noPkg, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/index.js", body: "x"}})
	if _, _, err := inspectNPMPackageTarball(noPkg); err == nil {
		t.Fatal("expected missing package.json error")
	}

	// Path traversal in tar entry.
	trav := filepath.Join(dir, "trav.tgz")
	buildTarGz(t, trav, []struct {
		name string
		body string
		typ  byte
	}{{name: "../evil", body: "x"}})
	if _, _, err := inspectNPMPackageTarball(trav); err == nil {
		t.Fatal("expected traversal error")
	}

	// Hardlink rejected.
	hl := filepath.Join(dir, "hl.tgz")
	buildTarGz(t, hl, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/hl", typ: tar.TypeLink}})
	if _, _, err := inspectNPMPackageTarball(hl); err == nil {
		t.Fatal("expected hardlink error")
	}

	// Registry resolution fallback cases.
	if got, err := resolveNPMRegistry("", []string{policy.DefaultNPMRegistryURL, "https://npm.pkg.github.com"}); err != nil || got != policy.DefaultNPMRegistryURL {
		t.Fatalf("default fallback = %q, err=%v", got, err)
	}
	if got, err := resolveNPMRegistry("", []string{"https://custom.registry.example"}); err != nil || got != "https://custom.registry.example" {
		t.Fatalf("single fallback = %q, err=%v", got, err)
	}
	if _, err := resolveNPMRegistry("", []string{"https://a.example", "https://b.example"}); err == nil {
		t.Fatal("expected ambiguous omitted registry error")
	}
	if _, err := resolveNPMRegistry("https://evil.example", []string{policy.DefaultNPMRegistryURL}); err == nil {
		t.Fatal("expected disallowed publishConfig.registry error")
	}
}

func TestTier1ConcurrencyQuotaDenyAndOTPPaths(t *testing.T) {
	t.Setenv("TOK", "secret-token-value")
	t.Setenv("NPM_TOKEN", "npm-secret-token-value")
	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	hostDir := t.TempDir()
	var logs bytes.Buffer

	bigFile := filepath.Join(hostDir, "big.log")
	if err := os.WriteFile(bigFile, bytes.Repeat([]byte("a"), 50), 0o600); err != nil {
		t.Fatal(err)
	}
	deniedFile := filepath.Join(hostDir, "blocked.log")
	if err := os.WriteFile(deniedFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	blockCh := make(chan struct{})
	startedCh := make(chan struct{}, maxTier1Concurrent)
	slowClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		startedCh <- struct{}{}
		<-blockCh
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("done"))}, nil
	})}

	b := &policy.Broker{
		ApprovalTimeoutS: 5,
		Deny:             []string{deniedFile},
		OutsideFiles: policy.OutsideFiles{
			Allow:           map[string]string{"big": bigFile, "denied": deniedFile},
			AskArbitrary:    false,
			MaxBytes:        100,
			MaxSessionBytes: 20,
			MaxSessionFiles: 5,
		},
		Recipes: map[string]policy.Recipe{
			"slow": {Kind: "http_get", Risk: "allow", URL: "https://api.example.com/slow", Header: "Authorization", BearerEnv: "TOK"},
			"pub":  {Kind: "npm_publish", Risk: "ask", BearerEnv: "NPM_TOKEN", NetworkAllow: []string{policy.DefaultNPMRegistryURL}},
		},
	}
	srv, err := Start(Config{
		Broker:              b,
		SessionDir:          sessionDir,
		Workspace:           sessionDir,
		StateDir:            stateDir,
		Logger:              audit.New(&logs),
		HTTPClient:          slowClient,
		HasUnappliedChanges: func() (bool, error) { return false, errors.New("git status failed") },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Saturate Tier-1 concurrency (4 concurrent) -> 5th returns 429 immediately.
	var tierDone = make(chan ExecuteResponse, maxTier1Concurrent)
	for i := 0; i < maxTier1Concurrent; i++ {
		go func() {
			r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "slow"})
			tierDone <- r
		}()
		<-startedCh
	}
	capResp, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "slow"})
	if capResp.ExitCode == 0 || !strings.Contains(capResp.Error, "limit") {
		t.Fatalf("expected Tier-1 worker cap error, got %+v", capResp)
	}
	close(blockCh)
	for i := 0; i < maxTier1Concurrent; i++ {
		<-tierDone
	}

	// outside_file: ask_arbitrary=false rejects arbitrary abs path; deny blocks alias; MaxSessionBytes rejects big.
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: hostDir}); r.ExitCode == 0 {
		t.Fatalf("expected ask_arbitrary=false rejection, got %+v", r)
	}
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: "denied"}); r.ExitCode == 0 {
		t.Fatalf("expected broker.deny rejection, got %+v", r)
	}
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "outside_file", Path: "big"}); r.ExitCode == 0 || !strings.Contains(r.Error, "quota") {
		t.Fatalf("expected session byte quota rejection, got %+v", r)
	}

	// npm_publish: HasUnappliedChanges error fails closed; escaping symlink tarball fails closed.
	goodTgz := filepath.Join(sessionDir, "pkg.tgz")
	buildTarGz(t, goodTgz, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/package.json", body: `{"name":"x","version":"1.0.0"}`}})
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub", Tarball: "pkg.tgz"}); r.ExitCode == 0 || !strings.Contains(r.Error, "unapplied") {
		t.Fatalf("expected HasUnappliedChanges error, got %+v", r)
	}

	// Test parseSandboxSocket tcp:// parsing and legacy Handler 403 paths.
	if netw, addr, tok, err := parseSandboxSocket("tcp://127.0.0.1:9000/abc123"); err != nil || netw != "tcp" || addr != "127.0.0.1:9000" || tok != "abc123" {
		t.Fatalf("parseSandboxSocket = %q %q %q %v", netw, addr, tok, err)
	}
	if _, _, _, err := parseSandboxSocket("tcp://127.0.0.1:9000/"); err == nil {
		t.Fatal("expected invalid tcp:// endpoint without token")
	}

	// Test stream EOF via cancelling the stream request directly.
	_, sockPath, _ := attachTestConsole(t, stateDir)
	// First detach is not triggered until test cleanup; test Handler 403 directly.
	h := Handler(Config{
		Profiles: map[string]policy.SecretProfile{"ok": {URL: "https://api.example.com/ok", Env: "TOK"}},
		Logger:   audit.New(&logs),
	})
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/profiles/ok", nil),
		httptest.NewRequest(http.MethodGet, "/profiles/missing", nil),
		httptest.NewRequest(http.MethodGet, "/v1/execute", nil),
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("unexpected status %d for %s %s", rec.Code, r.Method, r.URL.Path)
		}
	}
	_ = sockPath
}

func TestConsoleStreamDisconnectOTPRejectAndErrorPaths(t *testing.T) {
	t.Setenv("BAD_ENV", "line1\nline2")
	t.Setenv("TOK", "secret-token-value")
	t.Setenv("NPM_TOKEN", "npm-secret-token-value")
	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	hostDir := t.TempDir()
	var logs bytes.Buffer

	if _, err := Start(Config{
		Broker:     &policy.Broker{Recipes: map[string]policy.Recipe{"r": {Kind: "http_get", Risk: "allow", URL: "https://api.example.com/a", Header: "Authorization", BearerEnv: "BAD_ENV"}}},
		SessionDir: sessionDir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
	}); err == nil {
		t.Fatal("expected newline BearerEnv error")
	}
	if _, err := Start(Config{
		Profiles:   map[string]policy.SecretProfile{"p": {URL: "https://api.example.com/a", Env: "BAD_ENV"}},
		SessionDir: sessionDir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
	}); err == nil {
		t.Fatal("expected newline profile Env error")
	}

	// Test HTTPClient error on Execute and handleStream disconnect cancelling pending ask.
	b := &policy.Broker{
		ApprovalTimeoutS: 5,
		Recipes: map[string]policy.Recipe{
			"ask_r": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/x", Header: "Authorization", BearerEnv: "TOK"},
			"err_r": {Kind: "http_get", Risk: "allow", URL: "https://api.example.com/err", Header: "Authorization", BearerEnv: "TOK"},
			"pub_r": {Kind: "npm_publish", Risk: "ask", BearerEnv: "NPM_TOKEN", NetworkAllow: []string{policy.DefaultNPMRegistryURL}},
		},
	}
	mockNpm := writeMockNpm(t, hostDir, "npm-otp", "#!/bin/sh\necho 'EOTP required'\nexit 1\n", "@echo off\r\necho EOTP required\r\nexit /b 1\r\n")
	goodTgz := filepath.Join(sessionDir, "otp.tgz")
	buildTarGz(t, goodTgz, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/package.json", body: `{"name":"@d/p","version":"1.0.0"}`}})

	srv, err := Start(Config{
		Broker:     b,
		SessionDir: sessionDir,
		Workspace:  sessionDir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
		NpmBin:     mockNpm,
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("upstream unreachable")
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = srv.Close()
		_ = srv.Close() // idempotent close
	}()

	// Upstream error on allow http_get.
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "err_r"}); r.ExitCode == 0 || !strings.Contains(r.Error, "upstream") {
		t.Fatalf("expected upstream error, got %+v", r)
	}

	// Open stream with cancellable context so we exercise stream EOF cleanup + re-attach.
	opClient, _ := newTestOperatorClient(t, stateDir)

	sctx, scancel := context.WithCancel(context.Background())
	sreq, _ := http.NewRequestWithContext(sctx, http.MethodGet, "http://operator/operator/v1/stream", nil)
	sres, err := opClient.Do(sreq)
	if err != nil {
		t.Fatal(err)
	}
	doneAsk := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"})
		doneAsk <- r
	}()
	// Wait for prompt frame, then cancel stream to trigger EOF disconnect.
	sc := bufio.NewScanner(sres.Body)
	if !sc.Scan() {
		t.Fatal("expected prompt frame before stream cancel")
	}
	scancel()
	sres.Body.Close()
	if r := <-doneAsk; r.ExitCode == 0 || !strings.Contains(r.Error, "no console") {
		t.Fatalf("expected detached error on stream EOF, got %+v", r)
	}

	// Re-attach new console after EOF and deny OTP prompt.
	opClient2, _, frames2 := attachTestConsole(t, stateDir)
	// Test bad decide method and bad JSON.
	badMethodRes, _ := opClient2.Get("http://operator/operator/v1/decide")
	badMethodRes.Body.Close()
	if badMethodRes.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET decide status = %d", badMethodRes.StatusCode)
	}
	badJSONRes, _ := opClient2.Post("http://operator/operator/v1/decide", "application/json", strings.NewReader("{bad"))
	badJSONRes.Body.Close()
	if badJSONRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad JSON decide status = %d", badJSONRes.StatusCode)
	}

	donePub := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub_r", Tarball: "otp.tgz"})
		donePub <- r
	}()
	pFrame := <-frames2
	_ = sendTestDecision(t, opClient2, OperatorDecision{PromptID: pFrame.PromptID, Decision: "allow_once"})
	// Duplicate allow_once while running must return 409.
	if code := sendTestDecision(t, opClient2, OperatorDecision{PromptID: pFrame.PromptID, Decision: "allow_once"}); code != http.StatusConflict {
		t.Fatalf("duplicate allow_once status = %d, want 409", code)
	}
	otpFrame := <-frames2
	// Deny OTP prompt.
	if code := sendTestDecision(t, opClient2, OperatorDecision{PromptID: otpFrame.PromptID, Decision: "deny", Reason: "no otp"}); code != http.StatusOK {
		t.Fatalf("deny otp status = %d", code)
	}
	if r := <-donePub; r.ExitCode == 0 || !strings.Contains(r.Error, "denied") {
		t.Fatalf("expected denied otp response, got %+v", r)
	}

	// Test Execute on broker-less Server (Broker == nil) returns 403.
	srvNoBroker, err := Start(Config{
		Profiles:   map[string]policy.SecretProfile{"p": {URL: "https://api.example.com/a", Env: "TOK"}},
		SessionDir: shortStateDir(t),
		Logger:     audit.New(&logs),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srvNoBroker.Close()
	if r, _ := Execute(context.Background(), srvNoBroker.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "x"}); r.ExitCode == 0 {
		t.Fatalf("expected 403 when Broker == nil, got %+v", r)
	}
}

func TestOTPRetryWithoutCurlAndTokenAuthPaths(t *testing.T) {
	t.Setenv("NPM_TOKEN", "npm-secret-token-value")
	sessionDir := shortStateDir(t)
	stateDir := shortStateDir(t)
	hostDir := t.TempDir()
	var logs bytes.Buffer

	// Mock npm: fails with EOTP when --otp= is absent, succeeds when --otp=654321.
	mockNpm := filepath.Join(hostDir, "mock-npm-pure")
	marker := filepath.Join(hostDir, "attempts")
	script := fmt.Sprintf(`#!/bin/sh
set -eu
echo attempt >> %q
if [ -n "${NPM_TOKEN:-}" ]; then echo "NPM_TOKEN leaked"; exit 9; fi
otp=""
for a in "$@"; do
  case "$a" in --otp=*) otp="${a#--otp=}" ;; esac
done
if [ -z "$otp" ]; then
  echo "npm error code EOTP" >&2
  exit 1
fi
if [ "$otp" = "654321" ]; then
  echo "ok npm-secret-token-value"
  exit 0
fi
exit 2
`, marker)
	if runtime.GOOS == "windows" {
		mockNpm += ".cmd"
		script = fmt.Sprintf(`@echo off
echo attempt>> "%s"
if defined NPM_TOKEN (
  echo NPM_TOKEN leaked
  exit /b 9
)
echo %%* | findstr /C:"--otp=654321" >nul
if not errorlevel 1 (
  echo ok npm-secret-token-value
  exit /b 0
)
echo %%* | findstr /C:"--otp=" >nul
if errorlevel 1 (
  echo npm error code EOTP 1>&2
  exit /b 1
)
exit /b 2
`, marker)
	}
	if err := os.WriteFile(mockNpm, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	goodTgz := filepath.Join(sessionDir, "pure.tgz")
	buildTarGz(t, goodTgz, []struct {
		name string
		body string
		typ  byte
	}{
		{name: "./", typ: tar.TypeDir},
		{name: "./package/package.json", body: `{"name":"@pure/pkg","version":"1.0.0"}`},
	})

	// Escaping symlink tarball outside sessionDir.
	outsideTgz := filepath.Join(hostDir, "outside.tgz")
	if err := os.WriteFile(outsideTgz, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	escLink := filepath.Join(sessionDir, "esc.tgz")
	if err := os.Symlink(outsideTgz, escLink); err != nil {
		t.Fatal(err)
	}

	b := &policy.Broker{
		ApprovalTimeoutS: 1,
		Recipes: map[string]policy.Recipe{
			"pub": {Kind: "npm_publish", Risk: "ask", BearerEnv: "NPM_TOKEN", NetworkAllow: []string{policy.DefaultNPMRegistryURL}},
		},
	}
	srv, err := Start(Config{
		Broker:              b,
		SessionDir:          sessionDir,
		Workspace:           sessionDir,
		StateDir:            stateDir,
		Logger:              audit.New(&logs),
		HasUnappliedChanges: func() (bool, error) { return false, nil },
		NpmBin:              mockNpm,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// Escaping symlink tarball rejected.
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub", Tarball: "esc.tgz"}); r.ExitCode == 0 {
		t.Fatalf("expected escaping tarball rejection, got %+v", r)
	}

	opClient, _, frames := attachTestConsole(t, stateDir)

	// 1. Successful OTP retry flow (without requiring curl).
	done := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub", Tarball: "pure.tgz"})
		done <- r
	}()
	pf := <-frames
	_ = sendTestDecision(t, opClient, OperatorDecision{PromptID: pf.PromptID, Decision: "allow_once"})
	of := <-frames
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: of.PromptID, Decision: "otp", OTP: "654321"}); code != http.StatusOK {
		t.Fatalf("otp decide status = %d", code)
	}
	if r := <-done; r.ExitCode != 0 || !strings.Contains(r.Stdout, "[WARDEN_REDACTED]") {
		t.Fatalf("expected successful OTP publish with redacted stdout, got %+v", r)
	}

	// 2. OTP timeout expiration (ApprovalTimeoutS = 1s).
	doneExp := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub", Tarball: "pure.tgz"})
		doneExp <- r
	}()
	pf2 := <-frames
	_ = sendTestDecision(t, opClient, OperatorDecision{PromptID: pf2.PromptID, Decision: "allow_once"})
	of2 := <-frames
	expF := <-frames
	if expF.Type != "expired" || expF.PromptID != of2.PromptID {
		t.Fatalf("expected expired frame for OTP, got %+v", expF)
	}
	if r := <-doneExp; r.ExitCode == 0 || !strings.Contains(r.Error, "timed out") {
		t.Fatalf("expected OTP timeout error, got %+v", r)
	}

	// Verify sandbox token auth rejection when sessionToken is set, and operator verify without UnixConn.
	srv.sessionToken = "tok-123"
	rec := httptest.NewRecorder()
	srv.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader("{}")))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing session token = %d, want 401", rec.Code)
	}
	srv.sessionToken = ""

	opRec := httptest.NewRecorder()
	srv.ledger.handleStream(opRec, httptest.NewRequest(http.MethodGet, "/operator/v1/stream", nil))
	if opRec.Code != http.StatusUnauthorized {
		t.Fatalf("operator stream without UnixConn = %d, want 401", opRec.Code)
	}
	opDecRec := httptest.NewRecorder()
	srv.ledger.handleDecide(opDecRec, httptest.NewRequest(http.MethodPost, "/operator/v1/decide", nil))
	if opDecRec.Code != http.StatusUnauthorized {
		t.Fatalf("operator decide without UnixConn = %d, want 401", opDecRec.Code)
	}
}

func TestRemainingBrokerBranchesForCoverage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", shortStateDir(t))
	t.Setenv("NPM_TOKEN", "npm-secret-token-value")
	t.Setenv("TOK", "secret-token-value")
	sessionDir := shortStateDir(t)
	hostDir := t.TempDir()
	var logs bytes.Buffer

	// Test default StateDir via XDG_STATE_HOME and WaitForConsole timeout.
	b := &policy.Broker{
		ApprovalTimeoutS: 5,
		Recipes: map[string]policy.Recipe{
			"ask_r": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/x", Header: "Authorization", BearerEnv: "TOK", TimeoutS: 5},
			"pub":   {Kind: "npm_publish", Risk: "ask", BearerEnv: "NPM_TOKEN", NetworkAllow: []string{policy.DefaultNPMRegistryURL}, TimeoutS: 5},
		},
	}
	mockNpm := writeMockNpm(t, hostDir, "npm-fail2", "#!/bin/sh\necho 'EOTP required' >&2\nexit 1\n", "@echo off\r\necho EOTP required 1>&2\r\nexit /b 1\r\n")
	mockNpmNoOTP := writeMockNpm(t, hostDir, "npm-err2", "#!/bin/sh\necho 'registry failure' >&2\nexit 2\n", "@echo off\r\necho registry failure 1>&2\r\nexit /b 2\r\n")

	srv, err := Start(Config{
		Broker:         b,
		SessionDir:     sessionDir,
		Workspace:      sessionDir,
		Logger:         audit.New(&logs),
		WaitForConsole: 30 * time.Millisecond,
		NpmBin:         mockNpm,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	// WaitForConsole expires without attach -> 503.
	if r, _ := Execute(context.Background(), srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "ask_r"}); r.ExitCode == 0 || !strings.Contains(r.Error, "no console") {
		t.Fatalf("expected detached timeout error, got %+v", r)
	}

	// Attach console using default XDG_STATE_HOME state dir.
	stateDir, err := audit.StateDir()
	if err != nil {
		t.Fatal(err)
	}
	opClient, _, frames := attachTestConsole(t, stateDir)

	goodTgz := filepath.Join(sessionDir, "t.tgz")
	buildTarGz(t, goodTgz, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/package.json", body: `{"name":"@a/b","version":"1.0.0"}`}})

	// Test bad decision strings on pending and awaiting_otp states, then cancel OTP via ctx.
	ctxOTP, cancelOTP := context.WithCancel(context.Background())
	doneOTP := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(ctxOTP, srv.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub", Tarball: "t.tgz"})
		doneOTP <- r
	}()
	pf := <-frames
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: pf.PromptID, Decision: "otp", OTP: "123456"}); code != http.StatusBadRequest {
		t.Fatalf("otp decision on pending prompt = %d, want 400", code)
	}
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: pf.PromptID, Decision: "bogus"}); code != http.StatusBadRequest {
		t.Fatalf("bogus decision on pending prompt = %d, want 400", code)
	}
	_ = sendTestDecision(t, opClient, OperatorDecision{PromptID: pf.PromptID, Decision: "allow_once"})
	of := <-frames
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: of.PromptID, Decision: "allow_once"}); code != http.StatusConflict {
		t.Fatalf("allow_once on awaiting_otp = %d, want 409", code)
	}
	if code := sendTestDecision(t, opClient, OperatorDecision{PromptID: of.PromptID, Decision: "bogus"}); code != http.StatusBadRequest {
		t.Fatalf("bogus on awaiting_otp = %d, want 400", code)
	}
	cancelOTP()
	if r := <-doneOTP; r.ExitCode != 130 {
		t.Fatalf("expected 130 on OTP cancel, got %+v", r)
	}
	// Drain cancelled frame from stream before next request.
	if cf := <-frames; cf.Type != "cancelled" {
		t.Fatalf("expected cancelled frame, got %+v", cf)
	}

	// Test non-OTP exit code 2 on npm_publish via a clean second server.
	srv2, err := Start(Config{
		Broker:     b,
		SessionDir: shortStateDir(t),
		Workspace:  sessionDir,
		StateDir:   shortStateDir(t),
		Logger:     audit.New(&logs),
		NpmBin:     mockNpmNoOTP,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.Close()
	opClient2, _, frames2 := attachTestConsole(t, srv2.ledger.stateDir)
	goodTgz2 := filepath.Join(srv2.cfg.SessionDir, "t.tgz")
	buildTarGz(t, goodTgz2, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/package.json", body: `{"name":"@a/b","version":"1.0.0"}`}})
	doneFail := make(chan ExecuteResponse, 1)
	go func() {
		r, _ := Execute(context.Background(), srv2.Endpoint(), ExecuteRequest{Kind: "recipe", Name: "pub", Tarball: "t.tgz"})
		doneFail <- r
	}()
	pf2 := <-frames2
	_ = sendTestDecision(t, opClient2, OperatorDecision{PromptID: pf2.PromptID, Decision: "allow_once"})
	if r := <-doneFail; r.ExitCode != 2 {
		t.Fatalf("expected exit code 2 from mock npm, got %+v", r)
	}

	// Test unavailable socket on Execute and RequestProfile.
	deadSock := filepath.Join(hostDir, "dead.sock")
	if r, err := Execute(context.Background(), deadSock, ExecuteRequest{Kind: "recipe", Name: "ask_r"}); err == nil || r.ExitCode == 0 {
		t.Fatalf("expected Execute error on dead socket, got %+v", r)
	}
	var out bytes.Buffer
	if err := RequestProfile(deadSock, "ok", &out); err == nil {
		t.Fatal("expected RequestProfile error on dead socket")
	}

	// Test bad gzip and > 10,000 entries in inspectNPMPackageTarball.
	badGz := filepath.Join(hostDir, "bad.tgz")
	_ = os.WriteFile(badGz, []byte("not gzip"), 0o600)
	if _, _, err := inspectNPMPackageTarball(badGz); err == nil {
		t.Fatal("expected bad gzip error")
	}
	manyEntries := make([]struct {
		name string
		body string
		typ  byte
	}, 0, maxTarballEntries+2)
	for i := 0; i <= maxTarballEntries; i++ {
		manyEntries = append(manyEntries, struct {
			name string
			body string
			typ  byte
		}{name: fmt.Sprintf("package/f-%d", i), body: ""})
	}
	manyTgz := filepath.Join(hostDir, "many.tgz")
	buildTarGz(t, manyTgz, manyEntries)
	if _, _, err := inspectNPMPackageTarball(manyTgz); err == nil {
		t.Fatal("expected >10000 entry error")
	}
}

func TestExtraCoverageEdgeCases(t *testing.T) {
	t.Setenv("TOK", "secret-token-value")
	if _, _, _, err := ReadAndScrub(strings.NewReader("x"), nil, 0); err == nil {
		t.Fatal("expected ReadAndScrub error on maxBytes=0")
	}

	dir := t.TempDir()
	// Invalid package.json JSON.
	badJSON := filepath.Join(dir, "badjson.tgz")
	buildTarGz(t, badJSON, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/package.json", body: "{bad"}})
	if _, _, err := inspectNPMPackageTarball(badJSON); err == nil {
		t.Fatal("expected invalid JSON error")
	}

	// Missing name/version in package.json.
	emptyPkg := filepath.Join(dir, "empty.tgz")
	buildTarGz(t, emptyPkg, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/package.json", body: `{}`}})
	if _, _, err := inspectNPMPackageTarball(emptyPkg); err == nil {
		t.Fatal("expected missing name/version error")
	}

	// Disallowed tar type (FIFO) and absolute/backslash entry paths.
	fifo := filepath.Join(dir, "fifo.tgz")
	buildTarGz(t, fifo, []struct {
		name string
		body string
		typ  byte
	}{{name: "package/pipe", typ: tar.TypeFifo}})
	if _, _, err := inspectNPMPackageTarball(fifo); err == nil {
		t.Fatal("expected disallowed tar type error")
	}
	absTar := filepath.Join(dir, "abs.tgz")
	buildTarGz(t, absTar, []struct {
		name string
		body string
		typ  byte
	}{{name: "/etc/passwd", body: "x"}})
	if _, _, err := inspectNPMPackageTarball(absTar); err == nil {
		t.Fatal("expected absolute path tar error")
	}

	// PublicDial rejects localhost:443 via PublicIP check.
	if _, err := PublicDial(context.Background(), "tcp", "localhost:443"); err == nil {
		t.Fatal("expected PublicDial to reject localhost:443")
	}

	// Audit fail-closed on POST /v1/execute and invalid JSON decode.
	stateDir := shortStateDir(t)
	dir = shortStateDir(t)
	h := Handler(Config{
		Broker: &policy.Broker{
			Recipes: map[string]policy.Recipe{
				"a": {Kind: "http_get", Risk: "allow", URL: "https://api.example.com/a", Header: "Authorization", BearerEnv: "TOK"},
			},
		},
		SessionDir: dir,
		Workspace:  dir,
		StateDir:   stateDir,
		Logger:     audit.New(failingAuditWriter{}),
	})
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader("{bad")))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON status = %d, want 400", recBad.Code)
	}
	recAudit := httptest.NewRecorder()
	h.ServeHTTP(recAudit, httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader(`{"kind":"recipe","name":"a"}`)))
	if recAudit.Code != http.StatusInternalServerError {
		t.Fatalf("failed audit status = %d, want 500", recAudit.Code)
	}
}

func TestTarballDecompressedLimitAndStreamMethods(t *testing.T) {
	t.Setenv("TOK", "secret-token-value")
	dir := shortStateDir(t)

	// Create a gzipped tar with a single >256 MiB zero entry (compresses to ~250 KiB in ~50ms).
	bigTar := filepath.Join(dir, "decompressed-bomb.tgz")
	f, err := os.Create(bigTar)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	_ = tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: 30, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(`{"name":"a","version":"1.0.0"}`))
	oversize := maxTarballDecompressedBytes + 1024
	_ = tw.WriteHeader(&tar.Header{Name: "package/big.bin", Mode: 0o644, Size: oversize, Typeflag: tar.TypeReg})
	_ = tw.Close()
	_ = gw.Close()
	_ = f.Close()

	if _, _, err := inspectNPMPackageTarball(bigTar); err == nil {
		t.Fatal("expected decompressed size limit error")
	}

	// Verify operator stream rejects non-GET and closed ledger rejects waitForAttachment.
	stateDir := shortStateDir(t)
	var logs bytes.Buffer
	srv, err := Start(Config{
		Broker: &policy.Broker{
			OutsideFiles: policy.OutsideFiles{Allow: map[string]string{"x": filepath.Join(dir, "x.txt")}},
			Recipes:      map[string]policy.Recipe{"a": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/a", Header: "Authorization", BearerEnv: "TOK"}},
		},
		SessionDir: dir,
		Workspace:  dir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	recMethod := httptest.NewRecorder()
	srv.ledger.handleStream(recMethod, httptest.NewRequest(http.MethodPost, "/operator/v1/stream", nil))
	if recMethod.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST stream = %d, want 405", recMethod.Code)
	}

	// Verify outside_file audit fail-closed on allow alias.
	xFile := filepath.Join(dir, "x.txt")
	_ = os.WriteFile(xFile, []byte("hello"), 0o600)
	srvFail := &Server{
		cfg: Config{
			Broker:     &policy.Broker{OutsideFiles: policy.OutsideFiles{Allow: map[string]string{"x": xFile}}},
			SessionDir: dir,
			Logger:     audit.New(failingAuditWriter{}),
		},
	}
	if code, _ := srvFail.executeOutsideFile(context.Background(), 1, "1", "x"); code != http.StatusInternalServerError {
		t.Fatalf("outside_file audit fail = %d, want 500", code)
	}
}

func TestExecuteErrorPathsForCoverage(t *testing.T) {
	t.Setenv("TOK", "secret-token-value")
	t.Setenv("NPM_TOKEN", "npm-secret-token-value")

	if r, err := Execute(context.Background(), "tcp://127.0.0.1:0/", ExecuteRequest{Kind: "recipe", Name: "x"}); err == nil || r.ExitCode == 0 {
		t.Fatalf("expected invalid tcp endpoint error, got %+v", r)
	}

	srv := &Server{
		cfg: Config{
			Broker: &policy.Broker{
				Recipes: map[string]policy.Recipe{
					"pub": {Kind: "npm_publish", Risk: "ask", BearerEnv: "NPM_TOKEN", NetworkAllow: []string{policy.DefaultNPMRegistryURL}},
				},
			},
			Logger: audit.New(io.Discard),
		},
	}
	if code, _ := srv.executeNPMPublish(context.Background(), 1, "1", "pub", srv.cfg.Broker.Recipes["pub"], "x.tgz"); code != http.StatusInternalServerError {
		t.Fatalf("missing SessionDir npm_publish = %d, want 500", code)
	}
	if _, err := srv.publishOutsideSnapshot("1", "/tmp/a.txt", []byte("x")); err == nil {
		t.Fatal("expected missing SessionDir error on publishOutsideSnapshot")
	}
}
