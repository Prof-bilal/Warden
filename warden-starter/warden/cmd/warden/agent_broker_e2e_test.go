//go:build linux

package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/warden-sandbox/warden/internal/agentworkspace"
	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
	"github.com/warden-sandbox/warden/internal/policy"
	linuxbackend "github.com/warden-sandbox/warden/internal/sandbox/linux"
)

func TestAgentBrokerBwrapE2E(t *testing.T) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		if os.Getenv("WARDEN_REQUIRE_AGENT_E2E") == "1" {
			t.Fatal("bubblewrap is required for TestAgentBrokerBwrapE2E")
		}
		t.Skip("bubblewrap unavailable")
	}
	probe := exec.Command(bwrap, "--unshare-user", "--unshare-net", "--ro-bind", "/usr", "/usr", "--ro-bind", "/lib", "/lib", "--ro-bind", "/lib64", "/lib64", "/usr/bin/true")
	if out, err := probe.CombinedOutput(); err != nil {
		if os.Getenv("WARDEN_REQUIRE_AGENT_E2E") == "1" {
			t.Fatalf("required sandbox unavailable: %s", out)
		}
		t.Skipf("user/network namespace unavailable: %s", out)
	}

	wardenBin := buildWarden(t)
	root := t.TempDir()
	hostDir := t.TempDir()
	stateDir, err := os.MkdirTemp("", "wb-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stateDir)

	outsideFile := filepath.Join(hostDir, "host-app.log")
	if err := os.WriteFile(outsideFile, []byte("outside log line with npm_e2e_secret_token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Fake npm binary verifying --ignore-scripts and absence of NPM_TOKEN in host publish env.
	mockNpm := filepath.Join(hostDir, "mock-npm-e2e")
	npmScript := `#!/bin/sh
set -eu
if [ -n "${NPM_TOKEN:-}" ]; then
  echo "NPM_TOKEN_LEAKED_TO_HOST_NPM"
  exit 9
fi
case " $* " in *" --ignore-scripts "*) ;; *) echo "MISSING_IGNORE_SCRIPTS"; exit 8;; esac
echo "published-ok npm_e2e_secret_token"
`
	if err := os.WriteFile(mockNpm, []byte(npmScript), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("NPM_TOKEN", "npm_e2e_secret_token")
	p := policy.Policy{
		Version:    2,
		Filesystem: policy.Filesystem{Write: []string{root}},
		Agent: &policy.Agent{
			Workspace: root,
		},
		Broker: &policy.Broker{
			ApprovalTimeoutS: 10,
			OutsideFiles: policy.OutsideFiles{
				AskArbitrary: true,
			},
			Recipes: map[string]policy.Recipe{
				"npm_pub": {
					Kind:         "npm_publish",
					Risk:         "ask",
					BearerEnv:    "NPM_TOKEN",
					NetworkAllow: []string{policy.DefaultNPMRegistryURL},
				},
			},
		},
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}

	session, err := agentworkspace.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	// Create package tarball inside session.Dir containing a prepublishOnly script attempting to print NPM_TOKEN.
	tgzPath := filepath.Join(session.Dir, "demo.tgz")
	tf, err := os.Create(tgzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(tf)
	tw := tar.NewWriter(gw)
	pkgBody := `{"name":"@e2e/demo","version":"1.0.0","scripts":{"prepublishOnly":"printenv NPM_TOKEN"}}`
	_ = tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(pkgBody)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(pkgBody))
	_ = tw.Close()
	_ = gw.Close()
	_ = tf.Close()

	var logs bytes.Buffer
	srv, err := broker.Start(broker.Config{
		Broker:     p.Broker,
		SessionDir: session.Dir,
		Workspace:  root,
		StateDir:   stateDir,
		Logger:     audit.New(&logs),
		NpmBin:     mockNpm,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	session.Policy.AgentSocket = srv.Endpoint()

	// Step 1: Verify detached console fails closed inside bwrap.
	detachedScript := `set -eu
if "$WARDEN_EXEC_BIN" agent exec --recipe npm_pub --tarball demo.tgz 2>/tmp/det.err; then
  echo "UNEXPECTED_DETACHED_SUCCESS"
  exit 1
fi
grep -q "warden console --session" /tmp/det.err
echo "DETACHED_FAILED_CLOSED"
`
	runInBwrap := func(script string) string {
		t.Helper()
		command := []string{"/usr/bin/sh", "-c", script}
		bargs, err := linuxbackend.BuildBwrapArgs(command, session.Policy)
		if err != nil {
			t.Fatal(err)
		}
		bargs = append(bargs, "--ro-bind", wardenBin, "/.warden/proxy-bridge")
		bargs = append(bargs, "--setenv", "WARDEN_AGENT_SOCKET", srv.Endpoint())
		bargs = append(bargs, "--setenv", "WARDEN_EXEC_BIN", "/.warden/proxy-bridge")
		cmd := exec.Command(bwrap, append(bargs, command...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("bwrap execution failed: %v\n%s", err, out)
		}
		return string(out)
	}

	if out := runInBwrap(detachedScript); !strings.Contains(out, "DETACHED_FAILED_CLOSED") {
		t.Fatalf("unexpected detached output:\n%s", out)
	}

	// Step 2: Attach simulated warden console and test npm_publish + outside_file inside bwrap.
	sessionsDir := filepath.Join(stateDir, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		t.Fatal(err)
	}
	var sockPath string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sock") {
			sockPath = filepath.Join(sessionsDir, e.Name())
		}
	}
	if sockPath == "" {
		t.Fatal("missing operator socket")
	}

	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sockPath)
		},
	}
	defer transport.CloseIdleConnections()
	opClient := &http.Client{Transport: transport}
	streamRes, err := opClient.Get("http://operator/operator/v1/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer streamRes.Body.Close()

	go func() {
		sc := bufio.NewScanner(streamRes.Body)
		for sc.Scan() {
			var f broker.OperatorFrame
			if json.Unmarshal(sc.Bytes(), &f) == nil && f.Type == "prompt" {
				raw, _ := json.Marshal(broker.OperatorDecision{PromptID: f.PromptID, Decision: "allow_once"})
				res, err := opClient.Post("http://operator/operator/v1/decide", "application/json", bytes.NewReader(raw))
				if err == nil {
					res.Body.Close()
				}
			}
		}
	}()

	attachedScript := `set -eu
pub_out=$("$WARDEN_EXEC_BIN" agent exec --recipe npm_pub --tarball demo.tgz)
echo "$pub_out" | grep -q "published-ok \[WARDEN_REDACTED\]"
snap=$("$WARDEN_EXEC_BIN" agent exec --read-file "$1")
grep -q "outside log line with \[WARDEN_REDACTED\]" "$snap"
if printf "tamper" >> "$snap" 2>/dev/null; then
  echo "SNAPSHOT_WRITABLE"
  exit 1
fi
echo "E2E_ATTACHED_OK"
`
	command := []string{"/usr/bin/sh", "-c", attachedScript, "sh", outsideFile}
	bargs, err := linuxbackend.BuildBwrapArgs(command, session.Policy)
	if err != nil {
		t.Fatal(err)
	}
	bargs = append(bargs, "--ro-bind", wardenBin, "/.warden/proxy-bridge")
	bargs = append(bargs, "--setenv", "WARDEN_AGENT_SOCKET", srv.Endpoint())
	bargs = append(bargs, "--setenv", "WARDEN_EXEC_BIN", "/.warden/proxy-bridge")
	cmd := exec.Command(bwrap, append(bargs, command...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("attached bwrap execution failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "E2E_ATTACHED_OK") || strings.Contains(string(out), "npm_e2e_secret_token") {
		t.Fatalf("attached bwrap verification failed:\n%s", out)
	}
}
