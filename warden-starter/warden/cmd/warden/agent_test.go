package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/warden-sandbox/warden/internal/agentworkspace"
	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
	"github.com/warden-sandbox/warden/internal/policy"
)

func TestCmdAgentExecFlagsAndExitCodes(t *testing.T) {
	var out, errBuf bytes.Buffer
	// Usage errors exit 2.
	for _, args := range [][]string{
		nil,
		{"--profile", "a", "--recipe", "b"},
		{"--tarball", "x.tgz"},
		{"--recipe", "r", "extra-arg"},
	} {
		code, err := cmdAgentExec(args, &out, &errBuf)
		if code != 2 || err == nil {
			t.Fatalf("cmdAgentExec(%v) = (%d, %v), want (2, err)", args, code, err)
		}
	}

	// Help exits 0.
	if code, err := cmdAgentExec([]string{"--help"}, &out, &errBuf); code != 0 || err != nil {
		t.Fatalf("cmdAgentExec(--help) = (%d, %v)", code, err)
	}

	// Missing WARDEN_AGENT_SOCKET exits 1.
	t.Setenv("WARDEN_AGENT_SOCKET", "")
	if code, err := cmdAgentExec([]string{"--recipe", "x"}, &out, &errBuf); code != 1 || err == nil {
		t.Fatalf("missing socket = (%d, %v), want (1, err)", code, err)
	}
}

func TestCmdAgentExecWithLiveBroker(t *testing.T) {
	t.Setenv("API_TOK", "secret-val-12345")
	base := ""
	if runtime.GOOS == "darwin" {
		base = "/tmp"
	}
	stateDir, err := os.MkdirTemp(base, "wb-cli-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stateDir)
	sessionDir := stateDir
	hostFile := filepath.Join(t.TempDir(), "app.log")
	_ = os.WriteFile(hostFile, []byte("log-line\n"), 0o600)

	var logs bytes.Buffer
	srv, err := broker.Start(broker.Config{
		Broker: &policy.Broker{
			Recipes: map[string]policy.Recipe{
				"get_api": {Kind: "http_get", Risk: "allow", URL: "https://api.example.com/ok", Header: "Authorization", BearerEnv: "API_TOK"},
				"ask_api": {Kind: "http_get", Risk: "ask", URL: "https://api.example.com/ask", Header: "Authorization", BearerEnv: "API_TOK"},
			},
			OutsideFiles: policy.OutsideFiles{
				Allow: map[string]string{"app": hostFile},
			},
		},
		SessionDir: sessionDir,
		Workspace:  sessionDir,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
		HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return httptest.NewRecorder().Result(), nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	t.Setenv("WARDEN_AGENT_SOCKET", srv.Endpoint())

	var out, errBuf bytes.Buffer
	if code, err := cmdAgentExec([]string{"--recipe", "get_api"}, &out, &errBuf); code != 0 || err != nil {
		t.Fatalf("exec --recipe get_api = (%d, %v)", code, err)
	}

	out.Reset()
	if code, err := cmdAgentExec([]string{"--read-file", "app"}, &out, &errBuf); code != 0 || err != nil {
		t.Fatalf("exec --read-file app = (%d, %v)", code, err)
	}
	wantOutside := filepath.Join(".warden", "outside") + string(filepath.Separator)
	if !strings.Contains(out.String(), wantOutside) {
		t.Fatalf("expected outside snapshot path (%q) on stdout, got %q", wantOutside, out.String())
	}

	// Detached ask returns 1 with console hint.
	if code, err := cmdAgentExec([]string{"--recipe", "ask_api"}, &out, &errBuf); code != 1 || err == nil || !strings.Contains(err.Error(), "warden console --session") {
		t.Fatalf("detached ask = (%d, %v)", code, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAgentPlatformHelpersAndRedactionCollection(t *testing.T) {
	if runtime.GOOS == "linux" && defaultExecBin() != "/.warden/proxy-bridge" {
		t.Fatalf("linux defaultExecBin = %q", defaultExecBin())
	}
	if !sameAgentPath("/tmp/a/../b", "/tmp/b") {
		t.Fatal("sameAgentPath failed on equivalent clean paths")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, ".env"), []byte("API=topsecret\n"), 0o600)
	t.Setenv("ENV_SECRET", "envsecretvalue")
	p := policy.Policy{
		Filesystem: policy.Filesystem{Write: []string{root}},
		Agent: &policy.Agent{
			Workspace: root,
			Redaction: policy.Redaction{
				Env:   []string{"ENV_SECRET"},
				Files: []policy.RedactedFile{{Path: ".env", Format: "dotenv", Fields: []string{"API"}}},
			},
		},
		Broker: &policy.Broker{OutsideFiles: policy.OutsideFiles{AskArbitrary: true}},
	}
	s, err := agentworkspace.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	secrets := collectRedactionSecrets(p, s)
	if len(secrets) != 2 {
		t.Fatalf("collectRedactionSecrets = %v, want 2 items", secrets)
	}
	if !brokerHasAskRules(p.Broker) {
		t.Fatal("expected brokerHasAskRules to detect AskArbitrary")
	}
	_ = context.Background()
}
