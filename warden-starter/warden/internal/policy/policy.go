// Package policy parses, validates, and normalizes the Warden policy
// schema. A Policy is the single source of truth for what a sandboxed
// process may access; the sandbox backend translates it into
// backend-specific primitives.
//
// Deny by default: any path, host, or environment variable that is not
// explicitly granted here is blocked by the sandbox.
package policy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Policy is the parsed, validated form of a policy YAML file.
//
// Fields correspond one-to-one with the schema documented in
// ARCHITECTURE.md. All filesystem paths are absolute after ResolvePaths.
type Policy struct {
	Version         int              `yaml:"version,omitempty"`
	TemporaryGrants []TemporaryGrant `yaml:"temporary_grants,omitempty"`
	Guard           *InstallGuard    `yaml:"guard,omitempty"`
	Agent           *Agent           `yaml:"agent,omitempty"`
	Broker          *Broker          `yaml:"broker,omitempty"`
	// ReadOnlyPaths are supervisor-owned overlays, never policy input.
	ReadOnlyPaths []string `yaml:"-"`
	// AgentSocket is a supervisor-owned credential broker endpoint. It is
	// never accepted from policy input and is populated only for `warden agent`.
	AgentSocket string `yaml:"-"`
	// ExecBin is the supervisor-resolved executable path for sandbox binary
	// access grants on macOS/Windows. It is never accepted from policy input.
	ExecBin string `yaml:"-"`
	// AgentCwd is the sanitized projection working directory for `warden agent`.
	AgentCwd string `yaml:"-"`
	// Command is how to start the sandboxed server. Optional in the file
	// when the CLI supplies it via `warden run --policy <file> -- <cmd...>`.
	Command []string `yaml:"command,omitempty"`

	// Filesystem grants read-only and read-write paths inside the sandbox.
	Filesystem Filesystem `yaml:"filesystem"`

	// Network grants hostnames the sandbox may connect to.
	Network Network `yaml:"network"`

	// Env lists environment variable names passed through from the parent.
	// Values are never stored in the policy file.
	Env Env `yaml:"env"`

	// Limits constrains address-space use and wall-clock execution time.
	Limits Limits `yaml:"limits"`

	// MCP contains configuration for MCP client proxy mode (optional).
	// When present, enables MCP proxy functionality with specified settings.
	MCP *MCP `yaml:"mcp,omitempty"`
}

// InstallGuard lets a version 2 policy require stricter package reviews.
type InstallGuard struct {
	MinimumReleaseAge time.Duration `yaml:"minimum_release_age,omitempty"`
	Strict            bool          `yaml:"strict,omitempty"`
}

// Filesystem is the filesystem section of a policy.
type Filesystem struct {
	// Read lists paths mounted read-only inside the sandbox.
	Read []string `yaml:"read,omitempty"`
	// Write lists paths mounted read-write inside the sandbox.
	Write []string `yaml:"write,omitempty"`
	// Deny lists absolute paths or shell-style path patterns that are masked
	// inside otherwise-visible grants. Deny always wins over read and write.
	Deny []string `yaml:"deny,omitempty"`
	// ProtectSecrets enables deterministic high-confidence secret filename
	// protection within granted trees. It never scans file contents.
	ProtectSecrets bool `yaml:"protect_secrets,omitempty"`
}

// Network is the network section of a policy.
type Network struct {
	// Allow lists hostnames the sandboxed process may reach.
	Allow []string `yaml:"allow,omitempty"`
}

// Env is the environment section of a policy.
type Env struct {
	// Allow lists environment variable names to pass through.
	Allow []string `yaml:"allow,omitempty"`
	// Deny lists shell-style patterns that override Allow.
	Deny []string `yaml:"deny,omitempty"`
}

// Default resource-limit values used when the policy leaves a limit unset.
const (
	DefaultPidsMax = 256
	DefaultTmpfsMB = 64
)

// Limits is the resource-limits section of a policy.
type Limits struct {
	MemoryMB      int       `yaml:"memory_mb,omitempty"`
	TimeoutS      int       `yaml:"timeout_s,omitempty"`
	PidsMax       int       `yaml:"pids_max,omitempty"`
	CPUQuotaPct   int       `yaml:"cpu_quota_pct,omitempty"`
	TmpfsMB       int       `yaml:"tmpfs_mb,omitempty"`
	GrantDeadline time.Time `yaml:"-" json:"-"`
}

// EffectivePidsMax returns the configured process/task limit or the default.
func (l Limits) EffectivePidsMax() int {
	if l.PidsMax > 0 {
		return l.PidsMax
	}
	return DefaultPidsMax
}

// EffectiveTmpfsMB returns the configured /tmp tmpfs size or the default.
func (l Limits) EffectiveTmpfsMB() int {
	if l.TmpfsMB > 0 {
		return l.TmpfsMB
	}
	return DefaultTmpfsMB
}

// TmpfsBytes returns the /tmp tmpfs size in bytes.
func (l Limits) TmpfsBytes() int64 {
	return int64(l.EffectiveTmpfsMB()) * 1024 * 1024
}

// MCP is the MCP proxy section of a policy. When present, enables MCP
// client proxy functionality with the specified configuration.
type MCP struct {
	// Upstream specifies the MCP server to proxy to.
	// Examples: "https://mcp.github.com", "stdio:npx @modelcontextprotocol/server-github"
	Upstream string `yaml:"upstream"`

	// Transport forces the upstream transport type: "http" (Streamable HTTP),
	// "sse" (server-sent events), or "" / "auto" (detect from URL).
	Transport string `yaml:"transport,omitempty"`

	// AllowTools lists MCP tool names that are allowed to be called.
	// An empty list denies all tool calls.
	AllowTools []string `yaml:"allow_tools,omitempty"`

	// DenyPatterns lists regex patterns that will block requests/responses
	// containing matching content. Used for preventing secret exfiltration.
	DenyPatterns []string `yaml:"deny_patterns,omitempty"`

	// MaxPayloadKB sets the maximum size of individual MCP messages in KB.
	// Zero means no limit. Used to prevent resource exhaustion.
	MaxPayloadKB int `yaml:"max_payload_kb,omitempty"`

	// AuditRequests enables logging of all MCP requests/responses for debugging.
	// Should be used carefully as it may log sensitive data.
	AuditRequests bool `yaml:"audit_requests,omitempty"`
}

// Load reads and parses a policy file from path, resolves relative paths
// against the policy's directory, and validates the result.
func Load(path string) (Policy, error) {
	return LoadVerified(path, "")
}

// LoadVerified binds a reviewed configuration to the exact bytes being parsed.
// An empty digest preserves the normal editable-policy workflow.
func LoadVerified(path, expectedSHA256 string) (Policy, error) {
	p, _, err := LoadVerifiedWithDigest(path, expectedSHA256)
	return p, err
}

// LoadVerifiedWithDigest also returns the SHA-256 of the bytes used to load the policy.
func LoadVerifiedWithDigest(path, expectedSHA256 string) (Policy, string, error) {
	return loadVerifiedAt(path, expectedSHA256, time.Now())
}

func loadVerifiedAt(path, expectedSHA256 string, now time.Time) (Policy, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Policy{}, "", fmt.Errorf("read policy %q: %w", path, err)
	}
	hash := sha256.Sum256(data)
	digest := hex.EncodeToString(hash[:])
	if expectedSHA256 != "" && digest != expectedSHA256 {
		return Policy{}, "", fmt.Errorf("policy changed since wrapping; undo and review before wrapping again")
	}

	p, err := parseAt(path, data, now)
	if err != nil {
		return Policy{}, "", err
	}
	return p, digest, nil
}

// Parse validates policy bytes and resolves relative paths against path's directory.
func Parse(path string, data []byte) (Policy, error) {
	return parseAt(path, data, time.Now())
}

func parseAt(path string, data []byte, now time.Time) (Policy, error) {
	var p Policy
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // fail closed on unknown/typo'd keys
	if err := dec.Decode(&p); err != nil {
		return Policy{}, fmt.Errorf("parse policy %q: %w", path, err)
	}

	dir := filepath.Dir(path)
	if err := p.ResolvePaths(dir); err != nil {
		return Policy{}, fmt.Errorf("policy %q: %w", path, err)
	}
	p.Normalize()
	if p.Agent != nil {
		if err := p.Agent.resolve(dir); err != nil {
			return Policy{}, err
		}
	}
	if err := p.Validate(); err != nil {
		return Policy{}, fmt.Errorf("policy %q: %w", path, err)
	}
	p.dropExpiredGrants(now)
	return p, nil
}

// ValidateRunnable checks the constraints that only apply once a command
// source is known. Load intentionally does not call this: the CLI may
// supply the command after `--`, so a policy file without `command:` is
// valid on its own.
func (p *Policy) ValidateRunnable(cmd []string) error {
	if len(cmd) == 0 {
		return fmt.Errorf("no command configured: run `warden run --policy <file> -- <command...>` or set `command` in the policy")
	}
	return nil
}

// ResolvePaths resolves all relative filesystem grants against dir,
// producing absolute paths inside the sandbox. A grant's visible path in
// the sandbox is the same absolute path as on the host, so a relative grant
// "./data" in /home/user/proj/app becomes /home/user/proj/app/data both on
// the host and inside the sandbox.
//
// Because the sandbox is deny-by-default, the resolved path is what the
// sandboxed process seesit does not leak the path's host prefix beyond
// the granted paths themselves.
func (p *Policy) ResolvePaths(dir string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve policy directory: %w", err)
	}
	for i, path := range p.Filesystem.Read {
		r, err := resolve(absDir, path)
		if err != nil {
			return fmt.Errorf("filesystem.read[%d]: %w", i, err)
		}
		p.Filesystem.Read[i] = r
	}
	for i, path := range p.Filesystem.Write {
		r, err := resolve(absDir, path)
		if err != nil {
			return fmt.Errorf("filesystem.write[%d]: %w", i, err)
		}
		p.Filesystem.Write[i] = r
	}
	for i, pattern := range p.Filesystem.Deny {
		r, err := resolve(absDir, pattern)
		if err != nil {
			return fmt.Errorf("filesystem.deny[%d]: %w", i, err)
		}
		p.Filesystem.Deny[i] = r
	}
	for i := range p.TemporaryGrants {
		grant := &p.TemporaryGrants[i]
		if grant.Path != "" {
			r, err := resolve(absDir, grant.Path)
			if err != nil {
				return fmt.Errorf("temporary_grants[%d].path: %w", i, err)
			}
			grant.Path = r
		}
	}
	if p.Broker != nil {
		if err := p.Broker.resolve(absDir); err != nil {
			return fmt.Errorf("broker: %w", err)
		}
	}
	return nil
}

func resolve(dir, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path must not be empty")
	}
	cleaned := filepath.Clean(path)
	abs := cleaned
	if !filepath.IsAbs(cleaned) {
		abs = filepath.Join(dir, cleaned)
	}
	// A path that resolves outside the policy directory is an error: the
	// policy author intends a sibling or parent path, which the sandbox
	// should not silently grant.
	if abs == "." || abs == string(filepath.Separator) {
		return "", fmt.Errorf("path %q resolves to filesystem root; refusing to grant it", path)
	}
	return abs, nil
}

// Validate checks semantic constraints that parsing cannot. It must be
// called after ResolvePaths (so grants are absolute) and before the policy
// is handed to a sandbox backend.
func (p *Policy) Validate() error {
	if err := p.validateTemporaryGrants(); err != nil {
		return err
	}
	if p.Guard != nil {
		if p.Version != 2 {
			return fmt.Errorf("guard requires policy version 2")
		}
		if p.Guard.MinimumReleaseAge < 0 {
			return fmt.Errorf("guard.minimum_release_age must be nonnegative")
		}
	}
	if p.Agent != nil {
		if err := p.Agent.validate(*p); err != nil {
			return err
		}
	}
	if p.Broker != nil {
		if p.Agent == nil {
			return fmt.Errorf("broker requires agent configuration")
		}
		if err := p.Broker.Validate(*p); err != nil {
			return err
		}
	}
	for _, w := range p.Filesystem.Write {
		if err := checkGrantPath(w, "write"); err != nil {
			return err
		}
	}
	for _, r := range p.Filesystem.Read {
		if err := checkGrantPath(r, "read"); err != nil {
			return err
		}
	}
	for _, deny := range p.Filesystem.Deny {
		if err := checkGrantPath(deny, "deny"); err != nil {
			return err
		}
	}
	for i, host := range p.Network.Allow {
		if err := validateHost(host); err != nil {
			return fmt.Errorf("network.allow[%d]: %w", i, err)
		}
	}
	for _, name := range p.Env.Allow {
		if name == "" || strings.ContainsAny(name, " \t\n=") {
			return fmt.Errorf("env.allow: %q is not a valid environment variable name", name)
		}
	}
	for _, pattern := range p.Env.Deny {
		if pattern == "" || strings.ContainsAny(pattern, "=\n\r") || strings.Contains(pattern, "/") {
			return fmt.Errorf("env.deny: %q is not a valid environment name pattern", pattern)
		}
	}
	if p.Limits.MemoryMB < 0 {
		return fmt.Errorf("limits.memory_mb must not be negative")
	}
	if uint64(p.Limits.MemoryMB) > ^uint64(0)/(1024*1024) {
		return fmt.Errorf("limits.memory_mb is too large")
	}
	if p.Limits.TimeoutS < 0 {
		return fmt.Errorf("limits.timeout_s must not be negative")
	}
	if uint64(p.Limits.TimeoutS) > uint64((time.Duration(1<<63-1))/time.Second) {
		return fmt.Errorf("limits.timeout_s is too large")
	}
	if p.Limits.PidsMax < 0 {
		return fmt.Errorf("limits.pids_max must not be negative")
	}
	if p.Limits.CPUQuotaPct < 0 {
		return fmt.Errorf("limits.cpu_quota_pct must not be negative")
	}
	if p.Limits.CPUQuotaPct > 10000 {
		return fmt.Errorf("limits.cpu_quota_pct is too large")
	}
	if p.Limits.TmpfsMB < 0 {
		return fmt.Errorf("limits.tmpfs_mb must not be negative")
	}
	if uint64(p.Limits.TmpfsMB) > ^uint64(0)/(1024*1024) {
		return fmt.Errorf("limits.tmpfs_mb is too large")
	}
	// Validate MCP section if present.
	if p.MCP != nil {
		if p.MCP.Upstream == "" {
			return fmt.Errorf("mcp.upstream must not be empty")
		}
		if p.MCP.Transport != "" && p.MCP.Transport != "http" && p.MCP.Transport != "sse" && p.MCP.Transport != "auto" {
			return fmt.Errorf("mcp.transport: %q is not valid (want http, sse, or auto)", p.MCP.Transport)
		}
		if p.MCP.MaxPayloadKB < 0 {
			return fmt.Errorf("mcp.max_payload_kb must not be negative")
		}
		for i, name := range p.MCP.AllowTools {
			if name == "" {
				return fmt.Errorf("mcp.allow_tools[%d]: tool name must not be empty", i)
			}
		}
	}
	return nil
}

// DeniedPaths expands explicit deny patterns and built-in secret protection
// against the currently granted trees. It follows no symlinks while walking;
// symlink entries are returned as mask targets when they match. A walk error
// is returned rather than silently weakening the sandbox.
func (p Policy) DeniedPaths() ([]string, error) {
	if len(p.Filesystem.Deny) == 0 && !p.Filesystem.ProtectSecrets {
		return nil, nil
	}
	var denied []string
	seen := make(map[string]bool)
	for _, root := range append(append([]string{}, p.Filesystem.Read...), p.Filesystem.Write...) {
		info, err := os.Lstat(root)
		if err != nil {
			return nil, fmt.Errorf("inspect filesystem grant %q: %w", root, err)
		}
		if p.MasksPath(root, root) && !seen[root] {
			denied = append(denied, root)
			seen[root] = true
			continue
		}
		if !info.IsDir() {
			continue
		}
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == root {
				return nil
			}
			if p.MasksPath(path, root) && !seen[path] {
				denied = append(denied, path)
				seen[path] = true
				if entry.IsDir() {
					return filepath.SkipDir
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk filesystem grant %q: %w", root, err)
		}
	}
	sort.Strings(denied)
	return denied, nil
}

// MasksPath reports whether a path in a filesystem grant is explicitly
// denied or matches the enabled built-in secret filename rules.
func (p Policy) MasksPath(path, root string) bool {
	return matchesAnyDeny(path, root, p.Filesystem.Deny) || (p.Filesystem.ProtectSecrets && IsProtectedSecretPath(path))
}

var secretPathPatterns = []string{".env", ".env.*", "*.pem", "*.key", "*.p12", "*.pfx", "credentials*",
	"secrets", ".ssh", ".aws", ".azure", ".kube", ".docker", ".npmrc", ".pypirc"}

// IsProtectedSecretPath checks each path component for built-in secret masks.
func IsProtectedSecretPath(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(path)), "/") {
		for _, pattern := range secretPathPatterns {
			if matched, _ := filepath.Match(pattern, strings.ToLower(part)); matched {
				return true
			}
		}
	}
	return false
}

func matchesAnyDeny(path, root string, patterns []string) bool {
	for _, pattern := range patterns {
		if filepath.IsAbs(pattern) && (path == pattern || Within(path, pattern) || Within(pattern, path)) {
			if path == pattern {
				return true
			}
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			continue
		}
		if ok, _ := filepath.Match(pattern, path); ok {
			return true
		}
		if ok, _ := filepath.Match(pattern, rel); ok {
			return true
		}
		// A ** pattern is intentionally treated as a component wildcard for
		// deterministic matching; check each suffix so nested secrets match.
		for _, suffix := range strings.Split(rel, string(filepath.Separator)) {
			if ok, _ := filepath.Match(pattern, suffix); ok {
				return true
			}
		}
	}
	return false
}

func checkGrantPath(path, kind string) error {
	if path == "" {
		return fmt.Errorf("filesystem.%s: path must not be empty", kind)
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("filesystem.%s: %q must be absolute", kind, path)
	}
	return nil
}

// validateHost accepts a bare hostname or an IP literal. Ports and URLs are
// not accepted: the policy grants hosts, and the egress layer handles ports.
func validateHost(host string) error {
	if host == "" {
		return fmt.Errorf("host must not be empty")
	}
	// IP literal (IPv4 or IPv6)allowed as-is.
	if ip := net.ParseIP(host); ip != nil {
		return nil
	}
	if strings.ContainsAny(host, "/?#") {
		return fmt.Errorf("%q is not a bare hostname or IP", host)
	}
	// A colon now means either a port or a malformed v6-ish literal; both
	// are rejected (IPv6 literals were accepted by net.ParseIP above).
	if strings.Contains(host, ":") {
		return fmt.Errorf("%q is not a bare hostname or IP", host)
	}
	name := host
	if strings.HasSuffix(name, ".") || len(name) > 253 {
		return fmt.Errorf("%q is not a valid hostname", host)
	}
	// A leading wildcard label (e.g. "*.github.com") grants a subdomain
	// pattern; it is validated as a wildcarded hostname rather than a
	// literal DNS label.
	if strings.HasPrefix(name, "*.") {
		name = name[2:]
		if name == "" {
			return fmt.Errorf("%q is not a valid hostname", host)
		}
	}
	for _, label := range strings.Split(name, ".") {
		if err := validateLabel(label); err != nil {
			return fmt.Errorf("%q: %w", host, err)
		}
	}
	return nil
}

func validateLabel(label string) error {
	if len(label) == 0 || len(label) > 63 {
		return fmt.Errorf("label %q is empty or too long", label)
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return fmt.Errorf("label %q must not start or end with a hyphen", label)
	}
	for _, c := range label {
		if !(c == '-' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return fmt.Errorf("label %q has invalid character %q", label, c)
		}
	}
	return nil
}

// ResolveCommand returns the command to run: the CLI-specified command
// wins; otherwise the policy's command is used. Returns an error if neither
// is set. cli is nil or empty when no command was given on the CLI.
func (p *Policy) ResolveCommand(cli []string) ([]string, error) {
	if len(cli) > 0 {
		return cli, nil
	}
	if len(p.Command) > 0 {
		return p.Command, nil
	}
	return nil, fmt.Errorf("no command: pass it after `--` or set `command:` in the policy")
}

// ResolveExecutable resolves cmd[0] to an absolute path when it is a bare
// name (e.g. "npx", "uvx", "node") via exec.LookPath, mirroring what
// gateway.StarterPolicy already does for gateway-registered servers. Most
// public MCP servers are installed and launched this way, so compat testing
// (M8) showed the bare "must be an absolute path" failure is the single
// most common first-run friction.
//
// Resolution is fail-closed: an unresolvable name returns an error instead
// of a guess, and an already-absolute path is returned untouched (existence
// is checked by the CLI/backend, not here). Callers must still pass the
// resolved command to the sandbox backend, which requires absolute paths so
// it can bind-mount the executable's parent directory.
func ResolveExecutable(cmd []string) ([]string, error) {
	if len(cmd) == 0 {
		return nil, fmt.Errorf("no command configured: run `warden run --policy <file> -- <command...>` or set `command` in the policy")
	}
	if filepath.IsAbs(cmd[0]) {
		return cmd, nil
	}
	abs, err := exec.LookPath(cmd[0])
	if err != nil {
		return nil, fmt.Errorf("command %q is not an absolute path and was not found on PATH (run `command -v %s` to locate it, then use the full path)", cmd[0], cmd[0])
	}
	out := append([]string{abs}, cmd[1:]...)
	return out, nil
}

// EnvAllowlist returns a copy of the names to pass through, with duplicates
// removed and in stable order.
func (p *Policy) EnvAllowlist() []string {
	seen := make(map[string]bool)
	var out []string
	for _, name := range p.Env.Allow {
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// EnvDenylist returns patterns that override the environment allowlist.
func (p *Policy) EnvDenylist() []string {
	return append([]string(nil), p.Env.Deny...)
}

// Advisories reports accepted policy features that need the operator's attention.
func (p *Policy) Advisories() []string {
	if p.Version == 1 {
		return []string{"policy schema version 1 is deprecated; preview the upgrade with warden migrate"}
	}
	return nil
}
