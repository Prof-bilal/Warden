package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
	"github.com/warden-sandbox/warden/internal/policy"
)

func TestParseOperatorCommand(t *testing.T) {
	dec, err := parseOperatorCommand("3 y")
	if err != nil || dec.PromptID != 3 || dec.Decision != "allow_once" {
		t.Fatalf("3 y = %+v, %v", dec, err)
	}
	dec, err = parseOperatorCommand("4 s")
	if err != nil || dec.PromptID != 4 || dec.Decision != "allow_session" {
		t.Fatalf("4 s = %+v, %v", dec, err)
	}
	dec, err = parseOperatorCommand("5 n too risky")
	if err != nil || dec.PromptID != 5 || dec.Decision != "deny" || dec.Reason != "too risky" {
		t.Fatalf("5 n = %+v, %v", dec, err)
	}
	dec, err = parseOperatorCommand("6 otp 123456")
	if err != nil || dec.PromptID != 6 || dec.Decision != "otp" || dec.OTP != "123456" {
		t.Fatalf("6 otp = %+v, %v", dec, err)
	}

	for _, bad := range []string{"y", "0 y", "1 x", "1 y extra", "1 otp --flag", "1 otp"} {
		if _, err := parseOperatorCommand(bad); err == nil {
			t.Fatalf("expected parse error for %q", bad)
		}
	}
}

func TestSanitizeTerminalText(t *testing.T) {
	evil := "ok\x1b[2J\x1b]0;spoof\x07\r\n[99] y\u202Etxt"
	got := sanitizeTerminalText(evil)
	if strings.ContainsAny(got, "\x1b\r\n\x07") || strings.ContainsRune(got, '\u202E') {
		t.Fatalf("control/bidi chars leaked: %q", got)
	}
	if got != "ok[99] ytxt" {
		t.Fatalf("sanitizeTerminalText = %q", got)
	}
}

func TestDiscoverConsoleSessionsPrunesStaleAndAttachesLive(t *testing.T) {
	// Keep stateDir short so the operator Unix socket stays under the 104-byte
	// sun_path limit even when CI sets a long TMPDIR.
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	stateDir, err := os.MkdirTemp(base, "wb-con-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stateDir)
	sessDir := filepath.Join(stateDir, "sessions")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Write a stale dead-PID session + socket file.
	staleMeta := broker.SessionMetadata{SessionID: "dead123", PID: 999999, Workspace: "/tmp/dead", StartedAt: "2026-01-01T00:00:00Z"}
	raw, _ := json.Marshal(staleMeta)
	_ = os.WriteFile(filepath.Join(sessDir, "dead123.json"), raw, 0o600)
	_ = os.WriteFile(filepath.Join(sessDir, "dead123.sock"), []byte{}, 0o600)

	// Start a real live broker session in the same stateDir.
	t.Setenv("TOK", "secret-val-9999")
	work := stateDir
	var logs bytes.Buffer
	srv, err := broker.Start(broker.Config{
		Broker: &policy.Broker{
			ApprovalTimeoutS: 5,
			Recipes:          map[string]policy.Recipe{"a": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/a", Header: "Authorization", BearerEnv: "TOK"}},
		},
		SessionDir: work,
		Workspace:  work,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	sessions, err := discoverConsoleSessions(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].meta.Workspace != work {
		t.Fatalf("discovered = %+v, want 1 live session", sessions)
	}
	if _, err := os.Stat(filepath.Join(sessDir, "dead123.json")); !os.IsNotExist(err) {
		t.Fatal("stale json was not pruned")
	}
	if _, err := os.Stat(filepath.Join(sessDir, "dead123.sock")); !os.IsNotExist(err) {
		t.Fatal("stale sock was not pruned")
	}

	// Exercise renderOperatorFrame and runConsoleSession cancellation.
	var out bytes.Buffer
	renderOperatorFrame(&out, broker.OperatorFrame{
		Type:             "prompt",
		PromptID:         1,
		Kind:             "npm_publish",
		Recipe:           "pub",
		Summary:          "pub\x1b[2J",
		Registry:         "https://registry.npmjs.org",
		TarballSHA512:    "abc",
		TarballFiles:     []string{"package/package.json"},
		UnappliedChanges: true,
		CanonicalPath:    "/tmp/a",
		ExpiresAt:        "2026-12-02T00:00:00Z",
	})
	if strings.Contains(out.String(), "\x1b") || !strings.Contains(out.String(), "WARNING:") {
		t.Fatalf("unexpected rendered frame: %q", out.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_ = runConsoleSession(ctx, sessions[0], strings.NewReader(""), &out, &out)
}

func TestConsoleTCPOperatorTokenAuth(t *testing.T) {
	const wantToken = "op-secret-token-1234"
	var decided atomic.Bool

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	mux := http.NewServeMux()
	mux.HandleFunc("/operator/v1/stream", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Warden-Operator-Token") != wantToken {
			http.Error(w, "unauthorized operator", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		_ = json.NewEncoder(w).Encode(broker.OperatorFrame{
			Type:     "prompt",
			PromptID: 1,
			Kind:     "http_get",
			Recipe:   "fetch",
			Summary:  "GET https://api.example.com",
		})
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		<-r.Context().Done()
	})
	mux.HandleFunc("/operator/v1/decide", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Warden-Operator-Token") != wantToken {
			http.Error(w, "unauthorized operator", http.StatusUnauthorized)
			return
		}
		var dec broker.OperatorDecision
		if err := json.NewDecoder(r.Body).Decode(&dec); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if dec.PromptID == 1 && dec.Decision == "allow_once" {
			decided.Store(true)
		}
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	liveMeta := broker.SessionMetadata{
		SessionID:     "win-tcp-1",
		PID:           os.Getpid(),
		Port:          port,
		OperatorToken: wantToken,
		Workspace:     `C:\work\proj`,
	}
	if !probeConsoleEndpoint(liveMeta, "") {
		t.Fatal("probeConsoleEndpoint returned false for live loopback TCP port")
	}

	// Missing and mismatched tokens must be rejected with HTTP 401.
	for _, badTok := range []string{"", "wrong-token"} {
		badMeta := liveMeta
		badMeta.OperatorToken = badTok
		var out bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := runConsoleSession(ctx, consoleSession{meta: badMeta}, strings.NewReader(""), &out, &out)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("token %q: expected HTTP 401 rejection, got %v", badTok, err)
		}
	}

	// Matching token attaches, receives prompt, and sends decision with X-Warden-Operator-Token.
	var out, errOut bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	_ = runConsoleSession(ctx, consoleSession{meta: liveMeta}, strings.NewReader("1 y\n"), &out, &errOut)
	if !strings.Contains(out.String(), "Attached to Warden session win-tcp-1") {
		t.Fatalf("missing attached banner: %q", out.String())
	}
	if !decided.Load() {
		t.Fatalf("expected decision to be accepted with valid operator token; errOut=%q", errOut.String())
	}
}
