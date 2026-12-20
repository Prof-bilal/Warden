//go:build linux

package linux

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/warden-sandbox/warden/internal/policy"
	"github.com/warden-sandbox/warden/internal/proxy"
)

// The Linux sandbox re-executes the test binary as its loopback proxy bridge.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "__proxy-bridge" {
		socket, listen, target, err := proxy.ParseBridgeArgs(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "proxy bridge:", err)
			os.Exit(2)
		}
		code, err := proxy.RunBridge(socket, listen, target)
		if err != nil {
			fmt.Fprintln(os.Stderr, "proxy bridge:", err)
			os.Exit(1)
		}
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func requireCgroupV2(t *testing.T) {
	t.Helper()
	scope, err := newCgroupScope(policy.Limits{MemoryMB: 64, PidsMax: 32})
	if err != nil {
		t.Skipf("cgroup v2 enforcement unavailable: %v", err)
	}
	scope.cleanup()
}

func requirePython(t *testing.T) string {
	t.Helper()
	if info, err := os.Stat("/usr/bin/python3"); err == nil && !info.IsDir() {
		return "/usr/bin/python3"
	}
	path, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable for cgroup integration tests")
	}
	return path
}

func TestCgroupMemoryLimitIntegration(t *testing.T) {
	requireBwrap(t)
	requireCgroupV2(t)
	python := requirePython(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	p := policy.Policy{
		Limits: policy.Limits{MemoryMB: 32, TimeoutS: 20, PidsMax: 64},
	}
	cmd := []string{python, "-c", "import time\nx = bytearray(128*1024*1024)\nfor i in range(0, len(x), 4096):\n    x[i] = 1\ntime.sleep(5)\n"}
	_, err := Run(cmd, p)
	var breach *LimitExceededError
	if !errors.As(err, &breach) {
		t.Fatalf("memory breach error = %v, want LimitExceededError", err)
	}
	if breach.Kind != "memory" {
		t.Fatalf("breach kind = %q, want memory", breach.Kind)
	}
	if !strings.Contains(err.Error(), "resource limit exceeded: memory") {
		t.Fatalf("memory breach message = %q", err.Error())
	}
}

func TestCgroupPidsLimitIntegration(t *testing.T) {
	requireBwrap(t)
	requireCgroupV2(t)
	python := requirePython(t)
	dir := t.TempDir()
	resultPath := filepath.Join(dir, "result.txt")
	script := `import os, sys, time
out = sys.argv[1]
children = []
stopped = 0
for _ in range(80):
    try:
        pid = os.fork()
    except OSError as exc:
        stopped = exc.errno
        break
    if pid == 0:
        time.sleep(10)
        os._exit(0)
    children.append(pid)
with open(out, "w") as f:
    f.write("%d %d\n" % (len(children), stopped))
for pid in children:
    try:
        os.kill(pid, 9)
    except OSError:
        pass
for pid in children:
    try:
        os.waitpid(pid, 0)
    except OSError:
        pass
`
	p := policy.Policy{
		Filesystem: policy.Filesystem{Write: []string{dir}},
		Limits:     policy.Limits{PidsMax: 24, MemoryMB: 256, TimeoutS: 30},
	}
	code, err := Run([]string{python, "-c", script, resultPath}, p)
	if err != nil {
		t.Fatalf("fork-bomb probe failed: exit=%d err=%v", code, err)
	}
	if code != 0 {
		t.Fatalf("fork-bomb probe exit code = %d, want 0", code)
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("read fork-bomb result: %v", err)
	}
	var children, stopped int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d %d", &children, &stopped); err != nil {
		t.Fatalf("parse fork-bomb result %q: %v", data, err)
	}
	if children <= 0 || children >= 80 {
		t.Fatalf("pids_max did not contain fork bomb: children=%d stopped=%d", children, stopped)
	}
	if children > p.Limits.PidsMax {
		t.Fatalf("fork bomb exceeded pids_max: children=%d limit=%d", children, p.Limits.PidsMax)
	}
	if stopped == 0 {
		t.Fatalf("fork bomb was not stopped with an errno: children=%d stopped=%d", children, stopped)
	}
}
