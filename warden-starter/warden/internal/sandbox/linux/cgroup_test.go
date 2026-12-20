//go:build linux

package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/warden-sandbox/warden/internal/policy"
)

func TestMemoryHighMB(t *testing.T) {
	cases := []struct {
		memoryMB int
		want     int
	}{
		{100, 85},
		{128, 108},
		{8, 6},
		{1, 1},
	}
	for _, c := range cases {
		if got := memoryHighMB(c.memoryMB); got != c.want {
			t.Errorf("memoryHighMB(%d) = %d, want %d", c.memoryMB, got, c.want)
		}
	}
}

func TestCgroupSystemdCommandProperties(t *testing.T) {
	scope := &cgroupScope{
		kind:        "systemd",
		systemdRun:  "/usr/bin/systemd-run",
		systemdUnit: "warden-test.scope",
		limits: policy.Limits{
			MemoryMB:    128,
			PidsMax:     32,
			CPUQuotaPct: 50,
		},
	}
	cmd, env := scope.command("/usr/bin/true", []string{"--flag"}, []string{"PATH=/usr/bin", "HOME=/tmp/home"})
	args := strings.Join(cmd.Args, " ")
	for _, want := range []string{
		"--user", "--scope", "--quiet", "--unit=warden-test.scope",
		"--property=MemoryMax=128M",
		"--property=MemoryHigh=108M",
		"--property=MemorySwapMax=0",
		"--property=TasksMax=32",
		"--property=CPUQuota=50%",
		"-- /usr/bin/true --flag",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("systemd command args missing %q: %s", want, args)
		}
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "XDG_RUNTIME_DIR=") {
			// Outer systemd-run connection env may add it, but the inner
			// command wrapper strips it from the target environment.
			if !strings.Contains(args, "-u XDG_RUNTIME_DIR") {
				t.Fatalf("XDG_RUNTIME_DIR added without stripping it from target: %s", args)
			}
			return
		}
	}
}

func TestCgroupMemoryEventsDetection(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "memory.events"), []byte("low 0\nhigh 4\nmax 2\noom 0\noom_kill 1\noom_group_kill 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	scope := &cgroupScope{kind: "direct", directPath: dir}
	if !scope.memoryExceeded(policy.Limits{MemoryMB: 8}) {
		t.Fatal("oom_kill event was not detected")
	}
	if scope.memoryExceeded(policy.Limits{MemoryMB: 0}) {
		t.Fatal("memory limit 0 must not report a memory breach")
	}
	if err := os.WriteFile(filepath.Join(dir, "memory.events"), []byte("oom_kill 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if scope.memoryExceeded(policy.Limits{MemoryMB: 8}) {
		t.Fatal("zero oom_kill count reported a memory breach")
	}
}

func TestCgroupScopeCleanupKillsOrphans(t *testing.T) {
	requireCgroupV2(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	scope, err := newCgroupScope(policy.Limits{MemoryMB: 64, PidsMax: 32, TimeoutS: 5})
	if err != nil {
		t.Skipf("cgroup v2 enforcement unavailable: %v", err)
	}
	cmd, env := scope.command("/bin/sh", []string{"-c", "sleep 30 & echo $! > \"$1\"", "sh", pidFile}, os.Environ())
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if scope.kind == "direct" {
		cmd.SysProcAttr.UseCgroupFD = true
		cmd.SysProcAttr.CgroupFD = int(scope.directDir.Fd())
	}
	if err := cmd.Start(); err != nil {
		scope.cleanup()
		t.Fatal(err)
	}
	scope.afterStart(cmd.Process.Pid)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("scope cleanup probe failed: %v", err)
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		scope.cleanup()
		t.Fatal(err)
	}
	var pid int
	if _, err := fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &pid); err != nil {
		scope.cleanup()
		t.Fatalf("parse child pid %q: %v", data, err)
	}
	scope.cleanup()
	if pid <= 0 {
		t.Fatal("invalid orphan pid")
	}
	// Give the kernel a moment to reap the killed process.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := syscall.Kill(pid, 0); err != nil {
			break
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, 9)
			t.Fatalf("orphan process %d survived cgroup scope cleanup", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if scope.kind == "direct" {
		if _, err := os.Stat(scope.directPath); !os.IsNotExist(err) {
			t.Fatalf("direct cgroup leaf %q survived cleanup: %v", scope.directPath, err)
		}
	}
}
