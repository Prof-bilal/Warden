//go:build windows

package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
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
	windowsbackend "github.com/warden-sandbox/warden/internal/sandbox/windows"
)

func TestAgentOfflineUnprivilegedWindowsE2E(t *testing.T) {
	if os.Getenv("WARDEN_WIN_E2E_CHILD") == "1" {
		raw, err := os.ReadFile(".env")
		if err != nil {
			fmt.Fprintf(os.Stderr, "child read .env: %v\n", err)
			os.Exit(2)
		}
		if !strings.Contains(string(raw), "__WARDEN_REDACTED_") || strings.Contains(string(raw), "npm_win_offline_secret") {
			fmt.Fprintf(os.Stderr, "child .env not redacted: %q\n", string(raw))
			os.Exit(3)
		}
		if err := os.WriteFile(filepath.Join(".warden", "NOTICE.md"), []byte("tamper"), 0o600); err == nil {
			fmt.Fprintln(os.Stderr, "child unexpectedly wrote .warden/NOTICE.md")
			os.Exit(4)
		}
		updated := strings.Replace(string(raw), "PUBLIC_KEY=hello", "PUBLIC_KEY=updated", 1)
		if err := os.WriteFile(".env", []byte(updated), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "child write .env: %v\n", err)
			os.Exit(5)
		}
		os.Exit(0)
	}

	if !windowsbackend.Supported() {
		t.Skip("AppContainer unavailable on this Windows host")
	}

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(root, ".env")
	if err := os.WriteFile(envFile, []byte("NPM_TOKEN=npm_win_offline_secret\r\nPUBLIC_KEY=hello\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("NPM_TOKEN", "npm_win_offline_secret")
	t.Setenv("WARDEN_WIN_E2E_CHILD", "1")
	p := policy.Policy{
		Version:    2,
		Filesystem: policy.Filesystem{Write: []string{root}},
		Env:        policy.Env{Allow: []string{"WARDEN_WIN_E2E_CHILD"}},
		Agent: &policy.Agent{
			Workspace: root,
			Redaction: policy.Redaction{
				Env: []string{"NPM_TOKEN"},
				Files: []policy.RedactedFile{
					{Path: ".env", Format: "dotenv", Fields: []string{"NPM_TOKEN"}},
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

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}

	// Offline unprivileged run: no broker or network allowlist, so AppContainer
	// runs without WFP/Admin while enforcing denyWrite on .warden/NOTICE.md.
	code, err := windowsbackend.Run([]string{exe, "-test.run=^TestAgentOfflineUnprivilegedWindowsE2E$"}, session.Policy)
	if err != nil {
		t.Fatalf("windowsbackend.Run: %v", err)
	}
	if code != 0 {
		t.Fatalf("sandboxed child exited %d", code)
	}

	changes, err := session.Changes()
	if err != nil {
		t.Fatalf("session.Changes: %v", err)
	}
	if err := session.Apply(changes); err != nil {
		t.Fatalf("session.Apply (ReplaceFileW): %v", err)
	}
	applied, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(applied), "NPM_TOKEN=npm_win_offline_secret") || !strings.Contains(string(applied), "PUBLIC_KEY=updated") {
		t.Fatalf("expected protected NPM_TOKEN preserved and PUBLIC_KEY updated, got:\n%s", string(applied))
	}
}

func runChildExec(wardenBin string, args ...string) ([]byte, error) {
	cmd := exec.Command(wardenBin, args...)
	// AppContainer denies opening NUL for nil Stdin; provide an empty pipe instead.
	cmd.Stdin = strings.NewReader("")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.Bytes(), err
}

func TestAgentBrokerWindowsE2E(t *testing.T) {
	if os.Getenv("WARDEN_WIN_BROKER_CHILD") == "1" {
		wardenBin := os.Getenv("WARDEN_WIN_WARDEN_BIN")
		pubOut, err := runChildExec(wardenBin, "agent", "exec", "--recipe", "npm_pub", "--tarball", "demo.tgz")
		if err != nil {
			fmt.Fprintf(os.Stderr, "child npm_pub exec: %v\n%s\n", err, pubOut)
			os.Exit(2)
		}
		if err := os.WriteFile(os.Getenv("WARDEN_WIN_PUB_OUT"), pubOut, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "child write pubOut: %v\n", err)
			os.Exit(3)
		}
		snapOut, err := runChildExec(wardenBin, "agent", "exec", "--read-file", os.Getenv("WARDEN_WIN_OUTSIDE_FILE"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "child read-file exec: %v\n%s\n", err, snapOut)
			os.Exit(4)
		}
		if err := os.WriteFile(os.Getenv("WARDEN_WIN_SNAP_PATH"), snapOut, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "child write snapOut: %v\n", err)
			os.Exit(5)
		}
		os.Exit(0)
	}

	if err := windowsbackend.WFPSupported(); err != nil {
		if os.Getenv("WARDEN_REQUIRE_AGENT_E2E") == "1" {
			t.Fatalf("WFP is required for TestAgentBrokerWindowsE2E: %v", err)
		}
		t.Skipf("WFP unavailable on this Windows host: %v", err)
	}

	wardenBin := buildWarden(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hostDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()

	outsideFile := filepath.Join(hostDir, "host-app.log")
	if err := os.WriteFile(outsideFile, []byte("outside log line with npm_win_e2e_secret\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Mock npm.cmd verifying --ignore-scripts, ComSpec/PATHEXT/TEMP usability, and scrubbed NPM_TOKEN.
	mockNpm := filepath.Join(hostDir, "mock-npm.cmd")
	npmScript := `@echo off
if defined NPM_TOKEN (
  echo NPM_TOKEN_LEAKED_TO_HOST_NPM
  exit /b 9
)
echo %* | findstr /C:"--ignore-scripts" >nul
if errorlevel 1 (
  echo MISSING_IGNORE_SCRIPTS
  exit /b 8
)
echo published-ok npm_win_e2e_secret
`
	if err := os.WriteFile(mockNpm, []byte(npmScript), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("NPM_TOKEN", "npm_win_e2e_secret")
	p := policy.Policy{
		Version:    2,
		Filesystem: policy.Filesystem{Write: []string{root}},
		Env: policy.Env{Allow: []string{
			"WARDEN_WIN_BROKER_CHILD",
			"WARDEN_WIN_WARDEN_BIN",
			"WARDEN_WIN_OUTSIDE_FILE",
			"WARDEN_WIN_PUB_OUT",
			"WARDEN_WIN_SNAP_PATH",
		}},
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

	tgzPath := filepath.Join(session.Dir, "demo.tgz")
	tf, err := os.Create(tgzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(tf)
	tw := tar.NewWriter(gw)
	pkgBody := `{"name":"@e2e/win-demo","version":"1.0.0","scripts":{"prepublishOnly":"set NPM_TOKEN"}}`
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
	session.Policy.ExecBin = wardenBin

	// Discover operator TCP metadata written by broker.Start.
	sessions, err := discoverConsoleSessions(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].meta.Port == 0 || sessions[0].meta.OperatorToken == "" {
		t.Fatalf("unexpected Windows console sessions: %+v", sessions)
	}
	opMeta := sessions[0].meta

	opTransport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", opMeta.Port))
		},
	}
	defer opTransport.CloseIdleConnections()
	opClient := &http.Client{Transport: opTransport}

	// Verify operator endpoint rejects missing token.
	unauthRes, err := opClient.Get("http://operator/operator/v1/stream")
	if err != nil {
		t.Fatal(err)
	}
	unauthRes.Body.Close()
	if unauthRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without X-Warden-Operator-Token, got %d", unauthRes.StatusCode)
	}

	req, err := http.NewRequest(http.MethodGet, "http://operator/operator/v1/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Warden-Operator-Token", opMeta.OperatorToken)
	streamRes, err := opClient.Do(req)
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
				dreq, _ := http.NewRequest(http.MethodPost, "http://operator/operator/v1/decide", bytes.NewReader(raw))
				dreq.Header.Set("Content-Type", "application/json")
				dreq.Header.Set("X-Warden-Operator-Token", opMeta.OperatorToken)
				dres, err := opClient.Do(dreq)
				if err == nil {
					dres.Body.Close()
				}
			}
		}
	}()

	t.Setenv("WARDEN_AGENT_SOCKET", srv.Endpoint())
	t.Setenv("WARDEN_EXEC_BIN", wardenBin)

	// Run warden.exe agent exec inside AppContainer with WFP loopback port allowlist.
	pubOutFile := filepath.Join(session.Dir, "pub.out")
	snapPathFile := filepath.Join(session.Dir, "snap.path")
	t.Setenv("WARDEN_WIN_BROKER_CHILD", "1")
	t.Setenv("WARDEN_WIN_WARDEN_BIN", wardenBin)
	t.Setenv("WARDEN_WIN_OUTSIDE_FILE", outsideFile)
	t.Setenv("WARDEN_WIN_PUB_OUT", pubOutFile)
	t.Setenv("WARDEN_WIN_SNAP_PATH", snapPathFile)

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	code, err := windowsbackend.Run([]string{exe, "-test.run=^TestAgentBrokerWindowsE2E$"}, session.Policy)
	if err != nil {
		t.Fatalf("windowsbackend.Run: %v", err)
	}
	if code != 0 {
		t.Fatalf("sandboxed child exited %d", code)
	}

	pubOut, err := os.ReadFile(pubOutFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pubOut), "published-ok [WARDEN_REDACTED]") || strings.Contains(string(pubOut), "npm_win_e2e_secret") {
		t.Fatalf("unexpected npm_publish output:\n%s", string(pubOut))
	}

	snapPathBytes, err := os.ReadFile(snapPathFile)
	if err != nil {
		t.Fatal(err)
	}
	snapPath := strings.TrimSpace(string(snapPathBytes))
	snapData, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("read snapshot %q: %v", snapPath, err)
	}
	if !strings.Contains(string(snapData), "outside log line with [WARDEN_REDACTED]") || strings.Contains(string(snapData), "npm_win_e2e_secret") {
		t.Fatalf("unexpected snapshot contents:\n%s", string(snapData))
	}
}
