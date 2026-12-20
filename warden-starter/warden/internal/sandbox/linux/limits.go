//go:build linux

package linux

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/warden-sandbox/warden/internal/policy"
)

// LimitExceededError reports an enforced policy limit. Its explicit type
// lets the CLI distinguish a server failure from an intentional termination.
type LimitExceededError struct {
	Kind  string
	Limit string
}

func (e *LimitExceededError) Error() string {
	return fmt.Sprintf("resource limit exceeded: %s (%s)", e.Kind, e.Limit)
}

// waitWithLimits waits for cmd using the legacy fallback path. Production
// runs pass a cgroupScope through waitWithLimitsScoped so memory and pids
// limits are enforced by the kernel.
func waitWithLimits(cmd *exec.Cmd, limits policy.Limits) (*LimitExceededError, error) {
	limitErr, _, runErr := waitWithLimitsCtx(cmd, limits, nil)
	return limitErr, runErr
}

// waitWithLimitsCtx behaves like waitWithLimits but additionally aborts when
// ctx ends (interactive approval mode requesting a restart after a
// filesystem grant). restarted reports that cancellation, not process exit
// or a limit breach, ended the wait.
func waitWithLimitsCtx(cmd *exec.Cmd, limits policy.Limits, ctx context.Context) (limitErr *LimitExceededError, restarted bool, runErr error) {
	return waitWithLimitsCtxScoped(cmd, limits, ctx, nil)
}

func waitWithLimitsScoped(cmd *exec.Cmd, limits policy.Limits, scope *cgroupScope) (*LimitExceededError, error) {
	limitErr, _, runErr := waitWithLimitsCtxScoped(cmd, limits, nil, scope)
	return limitErr, runErr
}

// waitWithLimitsCtxScoped is the wall-clock timeout and approval-cancel
// supervisor. Memory is enforced by the cgroup scope with no periodic /proc
// reads. Only when scope is nil (cgroup v2 unavailable) does it enable the
// legacy 25ms RSS polling fallback.
func waitWithLimitsCtxScoped(cmd *exec.Cmd, limits policy.Limits, ctx context.Context, scope *cgroupScope) (limitErr *LimitExceededError, restarted bool, runErr error) {
	duration, reason := limits.WallClockLimit(time.Now())
	if limits.MemoryMB == 0 && reason == "" && ctx == nil {
		return nil, false, cmd.Wait()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var timeout <-chan time.Time
	var timer *time.Timer
	if reason != "" {
		timer = time.NewTimer(duration)
		defer timer.Stop()
		timeout = timer.C
	}

	// Fallback ONLY: cgroup v2 unavailable. On normal cgroup runs no ticker
	// or /proc sampling exists.
	var ticks <-chan time.Time
	var ticker *time.Ticker
	if scope == nil && limits.MemoryMB > 0 {
		ticker = time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		ticks = ticker.C
	}
	maxBytes := uint64(limits.MemoryMB) * 1024 * 1024

	var cancel <-chan struct{}
	if ctx != nil {
		cancel = ctx.Done()
	}
	for {
		select {
		case err := <-done:
			if scope != nil && limits.MemoryMB > 0 && scope.memoryExceeded(limits) {
				return &LimitExceededError{Kind: "memory", Limit: fmt.Sprintf("%dMB", limits.MemoryMB)}, false, err
			}
			return nil, false, err
		case <-cancel:
			// Approval restart: the group is terminated so the CLI can
			// respawn with the widened policy. The wait result is
			// meaningless here (we killed it on purpose), hence discarded.
			_ = terminateProcessGroup(cmd.Process.Pid, done)
			return nil, true, nil
		case <-timeout:
			if reason == "temporary grant expired" {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				return &LimitExceededError{Kind: reason, Limit: limits.GrantDeadline.UTC().Format(time.RFC3339Nano)}, false, <-done
			}
			err := terminateProcessGroup(cmd.Process.Pid, done)
			return &LimitExceededError{Kind: reason, Limit: fmt.Sprintf("%ds", limits.TimeoutS)}, false, err
		case <-ticks:
			used, err := processTreeRSS(cmd.Process.Pid)
			if err == nil && used > maxBytes {
				err := terminateProcessGroup(cmd.Process.Pid, done)
				return &LimitExceededError{Kind: "memory", Limit: fmt.Sprintf("%dMB", limits.MemoryMB)}, false, err
			}
		}
	}
}

func terminateProcessGroup(pid int, done <-chan error) error {
	// A negative PID signals the process group. Ignore ESRCH: the command may
	// have exited in the small race between monitoring and termination.
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case err := <-done:
		return err
	case <-time.After(750 * time.Millisecond):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		return <-done
	}
}

// processTreeRSS is only used by the cgroup-unavailable fallback path.
func processTreeRSS(root int) (uint64, error) {
	seen := make(map[int]bool)
	queue := []int{root}
	var total uint64
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		rss, err := processRSS(pid)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return 0, err
		}
		total += rss
		children, err := processChildren(pid)
		if err != nil && !os.IsNotExist(err) {
			return 0, err
		}
		queue = append(queue, children...)
	}
	return total, nil
}

func processRSS(pid int) (uint64, error) {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, fmt.Errorf("invalid VmRSS for pid %d", pid)
		}
		kb, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse VmRSS for pid %d: %w", pid, err)
		}
		return kb * 1024, nil
	}
	return 0, nil
}

func processChildren(pid int) ([]int, error) {
	paths, err := filepath.Glob(filepath.Join("/proc", strconv.Itoa(pid), "task", "*", "children"))
	if err != nil {
		return nil, err
	}
	var out []int
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, field := range strings.Fields(string(data)) {
			child, err := strconv.Atoi(field)
			if err == nil {
				out = append(out, child)
			}
		}
	}
	return out, nil
}
