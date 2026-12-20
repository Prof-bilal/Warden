//go:build linux

package linux

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/warden-sandbox/warden/internal/policy"
)

// cgroupScope represents one dedicated cgroup v2 leaf for a sandboxed run.
// It is either a directly delegated cgroup directory (child placed with
// clone3 CLONE_INTO_CGROUP / UseCgroupFD) or a transient systemd user scope.
type cgroupScope struct {
	limits policy.Limits
	kind   string // "direct" or "systemd"

	// direct cgroup v2 leaf
	directPath string
	directDir  *os.File

	// systemd-run --user --scope
	systemdRun      string
	systemctl       string
	systemdUnit     string
	systemdEnvStrip []string

	started bool

	watchFile   *os.File
	cleanupOnce sync.Once
}

// newCgroupScope creates a dedicated cgroup v2 leaf using direct user
// delegation when possible, otherwise a transient systemd user scope.
func newCgroupScope(limits policy.Limits) (*cgroupScope, error) {
	if scope, err := newDirectCgroupScope(limits); err == nil {
		return scope, nil
	} else {
		directErr := err
		if scope, sysErr := newSystemdCgroupScope(limits); sysErr == nil {
			return scope, nil
		} else {
			return nil, fmt.Errorf("direct cgroup v2: %v; systemd-run --user --scope: %v", directErr, sysErr)
		}
	}
}

func newDirectCgroupScope(limits policy.Limits) (*cgroupScope, error) {
	root, rel, err := cgroupV2Location()
	if err != nil {
		return nil, err
	}
	parent := filepath.Join(root, rel)
	available, err := readCgroupList(filepath.Join(parent, "cgroup.controllers"))
	if err != nil {
		return nil, fmt.Errorf("read cgroup controllers: %w", err)
	}
	needed := []string{"pids"}
	if limits.MemoryMB > 0 {
		needed = append(needed, "memory")
	}
	if limits.CPUQuotaPct > 0 {
		needed = append(needed, "cpu")
	}
	for _, controller := range needed {
		if !containsString(available, controller) {
			return nil, fmt.Errorf("controller %s is not available in %s", controller, parent)
		}
	}
	enabled, err := readCgroupList(filepath.Join(parent, "cgroup.subtree_control"))
	if err != nil {
		return nil, fmt.Errorf("read cgroup subtree_control: %w", err)
	}
	for _, controller := range needed {
		if containsString(enabled, controller) {
			continue
		}
		if err := writeCgroupFile(filepath.Join(parent, "cgroup.subtree_control"), "+"+controller); err != nil {
			return nil, fmt.Errorf("enable cgroup controller %s: %w", controller, err)
		}
	}

	var leaf string
	for attempt := 0; attempt < 5; attempt++ {
		name := "warden-" + strconv.Itoa(os.Getpid()) + "-" + randomHex(8)
		candidate := filepath.Join(parent, name)
		err := os.Mkdir(candidate, 0o755)
		if err == nil {
			leaf = candidate
			break
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("create cgroup leaf: %w", err)
		}
	}
	if leaf == "" {
		return nil, fmt.Errorf("create unique cgroup leaf: exhausted attempts")
	}

	cleanupLeaf := func() {
		_ = writeCgroupFile(filepath.Join(leaf, "cgroup.kill"), "1")
		_ = os.Remove(leaf)
	}

	if err := writeCgroupFile(filepath.Join(leaf, "pids.max"), strconv.Itoa(limits.EffectivePidsMax())); err != nil {
		cleanupLeaf()
		return nil, fmt.Errorf("set pids.max: %w", err)
	}
	if limits.MemoryMB > 0 {
		maxBytes := int64(limits.MemoryMB) * 1024 * 1024
		highBytes := maxBytes * 85 / 100
		if highBytes < 1 {
			highBytes = 1
		}
		if err := writeCgroupFile(filepath.Join(leaf, "memory.max"), strconv.FormatInt(maxBytes, 10)); err != nil {
			cleanupLeaf()
			return nil, fmt.Errorf("set memory.max: %w", err)
		}
		if err := writeCgroupFile(filepath.Join(leaf, "memory.high"), strconv.FormatInt(highBytes, 10)); err != nil {
			cleanupLeaf()
			return nil, fmt.Errorf("set memory.high: %w", err)
		}
		// Best-effort hardening: kill the whole leaf on OOM and prevent swap
		// from making the memory cap ineffective.
		_ = writeCgroupFileIfPresent(filepath.Join(leaf, "memory.oom.group"), "1")
		_ = writeCgroupFileIfPresent(filepath.Join(leaf, "memory.swap.max"), "0")
	}
	if limits.CPUQuotaPct > 0 {
		quota := limits.CPUQuotaPct * 1000
		if err := writeCgroupFile(filepath.Join(leaf, "cpu.max"), fmt.Sprintf("%d 100000", quota)); err != nil {
			cleanupLeaf()
			return nil, fmt.Errorf("set cpu.max: %w", err)
		}
	}

	dir, err := os.Open(leaf)
	if err != nil {
		cleanupLeaf()
		return nil, fmt.Errorf("open cgroup leaf: %w", err)
	}
	return &cgroupScope{
		limits:     limits,
		kind:       "direct",
		directPath: leaf,
		directDir:  dir,
	}, nil
}

func newSystemdCgroupScope(limits policy.Limits) (*cgroupScope, error) {
	runPath, err := exec.LookPath("systemd-run")
	if err != nil {
		return nil, fmt.Errorf("systemd-run not found")
	}
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		return nil, fmt.Errorf("systemctl not found")
	}
	if err := systemdUserScopeAvailable(runPath); err != nil {
		return nil, err
	}
	return &cgroupScope{
		limits:      limits,
		kind:        "systemd",
		systemdRun:  runPath,
		systemctl:   systemctl,
		systemdUnit: "warden-" + strconv.Itoa(os.Getpid()) + "-" + randomHex(8) + ".scope",
	}, nil
}

type systemdProbeResult struct {
	err error
}

var systemdProbeCache sync.Map

func systemdUserScopeAvailable(runPath string) error {
	key := runPath + "\x00" + os.Getenv("XDG_RUNTIME_DIR") + "\x00" + os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if cached, ok := systemdProbeCache.Load(key); ok {
		return cached.(systemdProbeResult).err
	}
	truePath, err := exec.LookPath("true")
	if err != nil {
		truePath = "/bin/true"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, runPath, "--user", "--scope", "--quiet", "--", truePath)
	cmd.Env = os.Environ()
	probeErr := cmd.Run()
	if probeErr != nil {
		probeErr = fmt.Errorf("systemd user scope unavailable: %w", probeErr)
	}
	systemdProbeCache.Store(key, systemdProbeResult{err: probeErr})
	return probeErr
}

// cgroupV2Location returns the cgroup2 mount point and the current process's
// cgroup path relative to that mount.
func cgroupV2Location() (root, rel string, err error) {
	rel, err = currentCgroupRelativePath()
	if err != nil {
		return "", "", err
	}
	if _, statErr := os.Stat("/sys/fs/cgroup/cgroup.controllers"); statErr == nil {
		return "/sys/fs/cgroup", rel, nil
	}
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return "", "", fmt.Errorf("read mountinfo: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, " - ", 2)
		if len(parts) != 2 {
			continue
		}
		right := strings.Fields(parts[1])
		if len(right) == 0 || right[0] != "cgroup2" {
			continue
		}
		left := strings.Fields(parts[0])
		if len(left) < 5 {
			continue
		}
		mountPoint := unescapeMountPath(left[4])
		mountRoot := unescapeMountPath(left[3])
		adjusted := rel
		if mountRoot != "/" && mountRoot != "" {
			trimmed := strings.TrimPrefix(rel, strings.TrimSuffix(mountRoot, "/"))
			adjusted = strings.TrimPrefix(trimmed, "/")
		}
		return mountPoint, adjusted, nil
	}
	return "", "", fmt.Errorf("cgroup v2 mount not found")
}

func currentCgroupRelativePath() (string, error) {
	data, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", fmt.Errorf("read /proc/self/cgroup: %w", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) == 3 && parts[0] == "0" && parts[1] == "" {
			return strings.TrimPrefix(parts[2], "/"), nil
		}
	}
	return "", fmt.Errorf("cgroup v2 entry not found in /proc/self/cgroup")
}

func unescapeMountPath(path string) string {
	return strings.ReplaceAll(path, `\040`, " ")
}

func readCgroupList(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(data)), nil
}

func writeCgroupFile(path, value string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(value)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func writeCgroupFileIfPresent(path, value string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return writeCgroupFile(path, value)
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(buf)
}

func memoryHighMB(memoryMB int) int {
	high := memoryMB * 85 / 100
	if high < 1 {
		high = 1
	}
	return high
}

// command builds the process command for this scope. For a systemd scope the
// child is wrapped in systemd-run; for a direct leaf the caller attaches the
// cgroup directory fd with SysProcAttr after setting up its own SysProcAttr.
func (s *cgroupScope) command(program string, args []string, targetEnv []string) (*exec.Cmd, []string) {
	if s == nil || s.kind != "systemd" {
		return exec.Command(program, args...), targetEnv
	}
	outerEnv := append([]string(nil), targetEnv...)
	envHas := func(name string) bool {
		prefix := name + "="
		for _, kv := range outerEnv {
			if strings.HasPrefix(kv, prefix) {
				return true
			}
		}
		return false
	}
	var strip []string
	for _, name := range []string{"XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS"} {
		if envHas(name) {
			continue
		}
		if value := os.Getenv(name); value != "" {
			outerEnv = append(outerEnv, name+"="+value)
			strip = append(strip, name)
		}
	}
	if !envHas("INVOCATION_ID") {
		strip = append(strip, "INVOCATION_ID")
	}

	sdArgs := []string{"--user", "--scope", "--quiet", "--unit=" + s.systemdUnit}
	if s.limits.MemoryMB > 0 {
		sdArgs = append(sdArgs,
			"--property=MemoryMax="+strconv.Itoa(s.limits.MemoryMB)+"M",
			"--property=MemoryHigh="+strconv.Itoa(memoryHighMB(s.limits.MemoryMB))+"M",
			"--property=MemorySwapMax=0",
		)
	}
	sdArgs = append(sdArgs, "--property=TasksMax="+strconv.Itoa(s.limits.EffectivePidsMax()))
	if s.limits.CPUQuotaPct > 0 {
		sdArgs = append(sdArgs, "--property=CPUQuota="+strconv.Itoa(s.limits.CPUQuotaPct)+"%")
	}
	sdArgs = append(sdArgs, "--")

	wrappedProgram, wrappedArgs := program, args
	if envPath, err := exec.LookPath("env"); err == nil && len(strip) > 0 {
		wrapper := make([]string, 0, len(strip)*2+len(args)+2)
		for _, name := range strip {
			wrapper = append(wrapper, "-u", name)
		}
		wrapper = append(wrapper, "--", program)
		wrapper = append(wrapper, args...)
		wrappedProgram = envPath
		wrappedArgs = wrapper
	}
	sdArgs = append(sdArgs, wrappedProgram)
	sdArgs = append(sdArgs, wrappedArgs...)
	return exec.Command(s.systemdRun, sdArgs...), outerEnv
}

func (s *cgroupScope) closeDirectFD() {
	if s != nil && s.directDir != nil {
		_ = s.directDir.Close()
		s.directDir = nil
	}
}

// afterStart finalizes the cgroup attachment and starts the event-driven
// memory.high watcher. It must be called immediately after cmd.Start.
func (s *cgroupScope) afterStart(pid int) {
	if s == nil {
		return
	}
	s.started = true
	s.closeDirectFD()
	path := s.directPath
	if s.kind == "systemd" {
		path = s.findSystemdCgroup(pid)
	}
	s.startMemoryWatcher(path)
}

func (s *cgroupScope) findSystemdCgroup(pid int) string {
	root, _, err := cgroupV2Location()
	if err != nil {
		return ""
	}
	procPath := "/proc/" + strconv.Itoa(pid) + "/cgroup"
	for attempt := 0; attempt < 100; attempt++ {
		data, readErr := os.ReadFile(procPath)
		if readErr == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				parts := strings.SplitN(line, ":", 3)
				if len(parts) == 3 && parts[0] == "0" && parts[1] == "" {
					full := filepath.Join(root, strings.TrimPrefix(parts[2], "/"))
					if filepath.Base(full) == s.systemdUnit {
						return full
					}
				}
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
	rel, err := currentCgroupRelativePath()
	if err != nil {
		return ""
	}
	parent := filepath.Dir(rel)
	if parent == "." {
		parent = ""
	}
	return filepath.Join(root, parent, s.systemdUnit)
}

// startMemoryWatcher uses inotify on memory.events so no polling loop is
// needed. When the 85% memory.high watermark is hit under swap.max=0, the
// kernel can throttle an allocation indefinitely before memory.max is
// reached. The event lets Warden lift memory.high to max so the kernel's
// MemoryMax OOM enforcement fires promptly. No /proc RSS sampling is used.
func (s *cgroupScope) startMemoryWatcher(cgroupPath string) {
	if s == nil || cgroupPath == "" || s.limits.MemoryMB <= 0 {
		return
	}
	eventsPath := filepath.Join(cgroupPath, "memory.events")
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		return
	}
	if _, err := syscall.InotifyAddWatch(fd, eventsPath, syscall.IN_MODIFY); err != nil {
		_ = syscall.Close(fd)
		return
	}
	watchFile := os.NewFile(uintptr(fd), "warden-memory-events")
	s.watchFile = watchFile
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := watchFile.Read(buf)
			if err != nil || n == 0 {
				return
			}
			data, err := os.ReadFile(eventsPath)
			if err != nil {
				return
			}
			if !hasMemoryHighEvent(data) {
				continue
			}
			_ = writeCgroupFile(filepath.Join(cgroupPath, "memory.high"), "max")
			return
		}
	}()
}

func hasMemoryHighEvent(data []byte) bool {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "high" {
			value, err := strconv.ParseUint(fields[1], 10, 64)
			return err == nil && value > 0
		}
	}
	return false
}

func (s *cgroupScope) closeWatcher() {
	if s != nil && s.watchFile != nil {
		_ = s.watchFile.Close()
		s.watchFile = nil
	}
}

// memoryExceeded reports whether the kernel killed a process in this scope
// because the configured memory limit was exceeded.
func (s *cgroupScope) memoryExceeded(limits policy.Limits) bool {
	if s == nil || limits.MemoryMB <= 0 {
		return false
	}
	switch s.kind {
	case "direct":
		data, err := os.ReadFile(filepath.Join(s.directPath, "memory.events"))
		if err != nil {
			return false
		}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 {
				continue
			}
			if fields[0] != "oom_kill" && fields[0] != "oom_group_kill" {
				continue
			}
			if value, err := strconv.ParseUint(fields[1], 10, 64); err == nil && value > 0 {
				return true
			}
		}
		return false
	case "systemd":
		deadline := time.Now().Add(750 * time.Millisecond)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			cmd := exec.CommandContext(ctx, s.systemctl, "--user", "show", s.systemdUnit, "--property=Result", "--value")
			cmd.Env = os.Environ()
			out, err := cmd.Output()
			cancel()
			result := strings.TrimSpace(string(out))
			if err == nil && result == "oom-kill" {
				return true
			}
			if err == nil && result != "" && result != "running" && result != "activating" {
				return false
			}
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	return false
}

// cleanup removes the cgroup leaf and kills any surviving processes so a
// normal exit, timeout, or approval restart leaves no scope or orphan behind.
func (s *cgroupScope) cleanup() {
	if s == nil {
		return
	}
	s.cleanupOnce.Do(func() {
		s.closeWatcher()
		switch s.kind {
		case "direct":
			s.closeDirectFD()
			if s.directPath == "" {
				return
			}
			// cgroup.kill atomically SIGKILLs every process in the leaf. Fall
			// back to signaling cgroup.procs on kernels without cgroup.kill.
			if err := writeCgroupFile(filepath.Join(s.directPath, "cgroup.kill"), "1"); err != nil {
				if data, readErr := os.ReadFile(filepath.Join(s.directPath, "cgroup.procs")); readErr == nil {
					for _, field := range strings.Fields(string(data)) {
						if pid, convErr := strconv.Atoi(field); convErr == nil && pid > 0 {
							_ = syscall.Kill(pid, syscall.SIGKILL)
						}
					}
				}
			}
			deadline := time.Now().Add(3 * time.Second)
			for {
				err := os.Remove(s.directPath)
				if err == nil || os.IsNotExist(err) {
					return
				}
				if time.Now().After(deadline) {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		case "systemd":
			if !s.started || s.systemctl == "" || s.systemdUnit == "" {
				return
			}
			runSystemctl := func(args ...string) {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, s.systemctl, append([]string{"--user"}, args...)...)
				cmd.Env = os.Environ()
				_ = cmd.Run()
			}
			runSystemctl("kill", "--kill-whom=all", "--signal=SIGKILL", s.systemdUnit)
			runSystemctl("stop", s.systemdUnit)
			runSystemctl("reset-failed", s.systemdUnit)
		}
	})
}

var cgroupFallbackOnce sync.Once

func logCgroupFallback(err error) {
	cgroupFallbackOnce.Do(func() {
		fmt.Fprintf(os.Stderr, "warden: debug: cgroup v2 unavailable (%v); using /proc RSS polling fallback\n", err)
	})
}
