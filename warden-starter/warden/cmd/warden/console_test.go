package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
	stateDir, err := os.MkdirTemp("", "wb-con-")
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
	work := t.TempDir()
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
