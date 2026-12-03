//go:build darwin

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
	"sync/atomic"
	"testing"

	"github.com/warden-sandbox/warden/internal/agentworkspace"
	"github.com/warden-sandbox/warden/internal/audit"
	"github.com/warden-sandbox/warden/internal/broker"
	"github.com/warden-sandbox/warden/internal/policy"
	darwinbackend "github.com/warden-sandbox/warden/internal/sandbox/darwin"
)

func TestAgentBrokerSeatbeltE2E(t *testing.T) {
	sandboxExec, err := exec.LookPath("sandbox-exec")
	if err != nil {
		if os.Getenv("WARDEN_REQUIRE_AGENT_E2E") == "1" {
			t.Fatal("sandbox-exec is required for TestAgentBrokerSeatbeltE2E")
		}
		t.Skip("sandbox-exec unavailable")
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
	// Keep stateDir short so the operator Unix socket stays under macOS's 104-byte sun_path limit.
	stateDir, err := os.MkdirTemp("/tmp", "wb-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stateDir)

	// Host .env with a protected secret to verify redaction and preservation on Apply.
	envFile := filepath.Join(root, ".env")
	if err := os.WriteFile(envFile, []byte("NPM_TOKEN=npm_e2e_secret_token\nPUBLIC_KEY=hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	allowedOutside := filepath.Join(hostDir, "allowed.txt")
	if err := os.WriteFile(allowedOutside, []byte("allowed outside content\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	askOutside := filepath.Join(hostDir, "host-app.log")
	if err := os.WriteFile(askOutside, []byte("outside log line with npm_e2e_secret_token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deniedOutside := filepath.Join(hostDir, "forbidden.txt")
	if err := os.WriteFile(deniedOutside, []byte("must never be readable\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Symlink inside workspace pointing outside: broker must reject symlink traversal.
	symlinkOutside := filepath.Join(hostDir, "link-to-forbidden.txt")
	if err := os.Symlink(deniedOutside, symlinkOutside); err != nil {
		t.Fatal(err)
	}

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
			Redaction: policy.Redaction{
				Env: []string{"NPM_TOKEN"},
				Files: []policy.RedactedFile{
					{Path: ".env", Format: "dotenv", Fields: []string{"NPM_TOKEN"}},
				},
			},
		},
		Broker: &policy.Broker{
			ApprovalTimeoutS: 10,
			OutsideFiles: policy.OutsideFiles{
				Allow:        map[string]string{"allowed": allowedOutside},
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
	session.Policy.ExecBin = wardenBin

	dummyProxySock := filepath.Join(stateDir, "egress.sock")
	runInSeatbelt := func(script string, extraArgs ...string) string {
		t.Helper()
		command := append([]string{"/bin/sh", "-c", script, "sh"}, extraArgs...)
		profile, err := darwinbackend.BuildSeatbeltProfile(command, session.Policy, dummyProxySock)
		if err != nil {
			t.Fatal(err)
		}
		pf, err := os.CreateTemp("", "warden-sb-e2e-*.sb")
		if err != nil {
			t.Fatal(err)
		}
		profilePath := pf.Name()
		defer os.Remove(profilePath)
		if _, err := pf.WriteString(profile); err != nil {
			pf.Close()
			t.Fatal(err)
		}
		_ = pf.Close()

		cmd := exec.Command(sandboxExec, append([]string{"-f", profilePath}, command...)...)
		cmd.Dir = session.Dir
		cmd.Env = []string{
			"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
			"HOME=" + session.Dir,
			"TMPDIR=" + os.TempDir(),
			"WARDEN_AGENT_SOCKET=" + srv.Endpoint(),
			"WARDEN_EXEC_BIN=" + wardenBin,
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("sandbox-exec failed: %v\n%s", err, out)
		}
		return string(out)
	}

	// Step 1: Verify detached console fails closed inside Seatbelt and .env is redacted.
	detachedScript := `set -eu
grep -q "__WARDEN_REDACTED_" .env
if "$WARDEN_EXEC_BIN" agent exec --recipe npm_pub --tarball demo.tgz 2>/tmp/det.err; then
  echo "UNEXPECTED_DETACHED_SUCCESS"
  exit 1
fi
grep -q "warden console --session" /tmp/det.err
echo "DETACHED_FAILED_CLOSED"
`
	if out := runInSeatbelt(detachedScript); !strings.Contains(out, "DETACHED_FAILED_CLOSED") {
		t.Fatalf("unexpected detached output:\n%s", out)
	}

	// Step 2: Attach simulated warden console (verifies LOCAL_PEERCRED UID matching on macOS).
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

	// Approve first two prompts (npm_pub + askOutside), deny the third (deniedOutside).
	var promptCount atomic.Int32
	go func() {
		sc := bufio.NewScanner(streamRes.Body)
		for sc.Scan() {
			var f broker.OperatorFrame
			if json.Unmarshal(sc.Bytes(), &f) == nil && f.Type == "prompt" {
				n := promptCount.Add(1)
				decision := "allow_once"
				if n >= 3 {
					decision = "deny"
				}
				raw, _ := json.Marshal(broker.OperatorDecision{PromptID: f.PromptID, Decision: decision})
				res, err := opClient.Post("http://operator/operator/v1/decide", "application/json", bytes.NewReader(raw))
				if err == nil {
					res.Body.Close()
				}
			}
		}
	}()

	attachedScript := `set -eu
# 1. allow-tier outside file snapshot is readable and immutable inside Seatbelt.
allow_snap=$("$WARDEN_EXEC_BIN" agent exec --read-file allowed)
grep -q "allowed outside content" "$allow_snap"
if printf "tamper" >> "$allow_snap" 2>/dev/null; then
  echo "ALLOW_SNAPSHOT_WRITABLE"
  exit 1
fi

# 2. ask-tier npm_publish approved via console; output scrubbed.
pub_out=$("$WARDEN_EXEC_BIN" agent exec --recipe npm_pub --tarball demo.tgz)
echo "$pub_out" | grep -q "published-ok \[WARDEN_REDACTED\]"

# 3. ask-tier outside file approved via console; snapshot read-only & scrubbed.
snap=$("$WARDEN_EXEC_BIN" agent exec --read-file "$1")
grep -q "outside log line with \[WARDEN_REDACTED\]" "$snap"
if printf "tamper" >> "$snap" 2>/dev/null; then
  echo "ASK_SNAPSHOT_WRITABLE"
  exit 1
fi

# 4. Denied ask-tier outside file and symlink fail closed.
if "$WARDEN_EXEC_BIN" agent exec --read-file "$2" 2>/dev/null; then
  echo "UNEXPECTED_DENIED_READ_SUCCESS"
  exit 1
fi
if "$WARDEN_EXEC_BIN" agent exec --read-file "$3" 2>/dev/null; then
  echo "UNEXPECTED_SYMLINK_READ_SUCCESS"
  exit 1
fi

# 5. Modify .env public key inside projected workspace to verify Apply preserves NPM_TOKEN.
sed -i '' 's/PUBLIC_KEY=hello/PUBLIC_KEY=updated/' .env
echo "E2E_ATTACHED_OK"
`
	out := runInSeatbelt(attachedScript, askOutside, deniedOutside, symlinkOutside)
	if !strings.Contains(out, "E2E_ATTACHED_OK") || strings.Contains(out, "npm_e2e_secret_token") {
		t.Fatalf("attached Seatbelt verification failed:\n%s", out)
	}

	// Step 3: Verify Apply preserves protected NPM_TOKEN while applying PUBLIC_KEY=updated.
	changes, err := session.Changes()
	if err != nil {
		t.Fatalf("session.Changes: %v", err)
	}
	if err := session.Apply(changes); err != nil {
		t.Fatalf("session.Apply: %v", err)
	}
	appliedEnv, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(appliedEnv), "NPM_TOKEN=npm_e2e_secret_token") || !strings.Contains(string(appliedEnv), "PUBLIC_KEY=updated") {
		t.Fatalf("expected protected NPM_TOKEN preserved and PUBLIC_KEY updated, got:\n%s", string(appliedEnv))
	}
}
