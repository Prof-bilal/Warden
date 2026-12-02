package policy

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	DefaultBrokerApprovalTimeoutS = 120
	DefaultBrokerRecipeTimeoutS   = 60
	DefaultOutsideMaxBytes        = 8 << 20
	DefaultOutsideMaxSessionBytes = 64 << 20
	DefaultOutsideMaxSessionFiles = 32
	DefaultNPMRegistryURL         = "https://registry.npmjs.org"
)

// Broker configures host-side credentialed recipes and read-only outside-file
// snapshots for `warden agent` sessions.
type Broker struct {
	Recipes          map[string]Recipe `yaml:"recipes,omitempty"`
	OutsideFiles     OutsideFiles      `yaml:"outside_files,omitempty"`
	Deny             []string          `yaml:"deny,omitempty"`
	ApprovalTimeoutS int               `yaml:"approval_timeout_s,omitempty"`
}

// Recipe defines one named host-side broker operation (`http_get` or `npm_publish`).
type Recipe struct {
	Kind         string   `yaml:"kind"`
	Risk         string   `yaml:"risk"`
	URL          string   `yaml:"url,omitempty"`
	Header       string   `yaml:"header,omitempty"`
	BearerEnv    string   `yaml:"bearer_env,omitempty"`
	NetworkAllow []string `yaml:"network_allow,omitempty"`
	TimeoutS     int      `yaml:"timeout_s,omitempty"`
}

// OutsideFiles configures read-only host file snapshots outside agent.workspace.
// Allow maps short alias names to host file paths.
type OutsideFiles struct {
	Allow           map[string]string `yaml:"allow,omitempty"`
	AskArbitrary    bool              `yaml:"ask_arbitrary,omitempty"`
	MaxBytes        int64             `yaml:"max_bytes,omitempty"`
	MaxSessionBytes int64             `yaml:"max_session_bytes,omitempty"`
	MaxSessionFiles int               `yaml:"max_session_files,omitempty"`
}

func (b *Broker) applyDefaults() {
	if b.ApprovalTimeoutS == 0 {
		b.ApprovalTimeoutS = DefaultBrokerApprovalTimeoutS
	}
	if b.OutsideFiles.MaxBytes == 0 {
		b.OutsideFiles.MaxBytes = DefaultOutsideMaxBytes
	}
	if b.OutsideFiles.MaxSessionBytes == 0 {
		b.OutsideFiles.MaxSessionBytes = DefaultOutsideMaxSessionBytes
	}
	if b.OutsideFiles.MaxSessionFiles == 0 {
		b.OutsideFiles.MaxSessionFiles = DefaultOutsideMaxSessionFiles
	}
	for name, r := range b.Recipes {
		if r.TimeoutS == 0 {
			r.TimeoutS = DefaultBrokerRecipeTimeoutS
		}
		switch r.Kind {
		case "http_get":
			if r.Header == "" {
				r.Header = "Authorization"
			}
		case "npm_publish":
			if len(r.NetworkAllow) == 0 {
				r.NetworkAllow = []string{DefaultNPMRegistryURL}
			}
		}
		b.Recipes[name] = r
	}
}

func (b *Broker) resolve(dir string) error {
	if b == nil {
		return nil
	}
	aliases := make([]string, 0, len(b.OutsideFiles.Allow))
	for alias := range b.OutsideFiles.Allow {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	for _, alias := range aliases {
		target := b.OutsideFiles.Allow[alias]
		expanded, err := expandTilde(target)
		if err != nil {
			return fmt.Errorf("outside_files.allow[%q]: %w", alias, err)
		}
		resolved, err := resolve(dir, expanded)
		if err != nil {
			return fmt.Errorf("outside_files.allow[%q]: %w", alias, err)
		}
		b.OutsideFiles.Allow[alias] = resolved
	}
	for i, entry := range b.Deny {
		if !isPathLikeDeny(entry) {
			continue
		}
		expanded, err := expandTilde(entry)
		if err != nil {
			return fmt.Errorf("deny[%d]: %w", i, err)
		}
		resolved, err := resolve(dir, expanded)
		if err != nil {
			return fmt.Errorf("deny[%d]: %w", i, err)
		}
		b.Deny[i] = resolved
	}
	return nil
}

func isPathLikeDeny(entry string) bool {
	return strings.HasPrefix(entry, "~/") ||
		strings.HasPrefix(entry, "~\\") ||
		filepath.IsAbs(entry) ||
		strings.ContainsAny(entry, "/\\")
}

func expandTilde(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", fmt.Errorf("resolve home directory for %q: %w", path, err)
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

// Validate checks semantic constraints on broker configuration and applies defaults.
func (b *Broker) Validate(p Policy) error {
	if b == nil {
		return nil
	}
	if p.Agent == nil {
		return fmt.Errorf("broker requires agent configuration")
	}
	if b.ApprovalTimeoutS < 0 {
		return fmt.Errorf("broker.approval_timeout_s must not be negative")
	}
	if b.OutsideFiles.MaxBytes < 0 {
		return fmt.Errorf("broker.outside_files.max_bytes must not be negative")
	}
	if b.OutsideFiles.MaxSessionBytes < 0 {
		return fmt.Errorf("broker.outside_files.max_session_bytes must not be negative")
	}
	if b.OutsideFiles.MaxSessionFiles < 0 {
		return fmt.Errorf("broker.outside_files.max_session_files must not be negative")
	}
	b.applyDefaults()

	if b.OutsideFiles.MaxBytes > 0 && b.OutsideFiles.MaxSessionBytes > 0 && b.OutsideFiles.MaxBytes > b.OutsideFiles.MaxSessionBytes {
		return fmt.Errorf("broker.outside_files.max_bytes cannot exceed max_session_bytes")
	}

	recipeNames := make([]string, 0, len(b.Recipes))
	for name := range b.Recipes {
		recipeNames = append(recipeNames, name)
	}
	sort.Strings(recipeNames)
	for _, name := range recipeNames {
		r := b.Recipes[name]
		if !validIdentifier(name) {
			return fmt.Errorf("broker.recipes[%q]: recipe names use letters, numbers, - or _", name)
		}
		if r.TimeoutS < 0 {
			return fmt.Errorf("broker.recipes[%q]: timeout_s must not be negative", name)
		}
		switch r.Risk {
		case "allow", "ask", "deny":
		default:
			return fmt.Errorf("broker.recipes[%q]: risk must be allow, ask, or deny", name)
		}
		switch r.Kind {
		case "http_get":
			if err := validateHTTPGetRecipe(name, r); err != nil {
				return err
			}
		case "npm_publish":
			if err := validateNPMPublishRecipe(name, r); err != nil {
				return err
			}
			b.Recipes[name] = r
		default:
			return fmt.Errorf("broker.recipes[%q]: unsupported kind %q", name, r.Kind)
		}
	}

	aliases := make([]string, 0, len(b.OutsideFiles.Allow))
	for alias := range b.OutsideFiles.Allow {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	for _, alias := range aliases {
		if !validIdentifier(alias) {
			return fmt.Errorf("broker.outside_files.allow[%q]: alias names use letters, numbers, - or _", alias)
		}
		target := b.OutsideFiles.Allow[alias]
		if !filepath.IsAbs(target) {
			return fmt.Errorf("broker.outside_files.allow[%q]: target %q must be absolute after resolution", alias, target)
		}
		if IsProtectedHostPath(target, nil) {
			return fmt.Errorf("broker.outside_files.allow[%q]: target %q is a protected host path", alias, target)
		}
		if b.DenyMatches(target) {
			return fmt.Errorf("broker.outside_files.allow[%q]: target %q is blocked by broker.deny", alias, target)
		}
	}

	return nil
}

func validateHTTPGetRecipe(name string, r Recipe) error {
	u, err := validateSecretProfileURL(r.URL)
	if err != nil {
		return fmt.Errorf("broker.recipes[%q]: %w", name, err)
	}
	if !validEnvName(r.BearerEnv) {
		return fmt.Errorf("broker.recipes[%q]: invalid bearer_env name", name)
	}
	if !validHTTPHeaderName(r.Header) {
		return fmt.Errorf("broker.recipes[%q]: invalid HTTP header name %q", name, r.Header)
	}
	if len(r.NetworkAllow) > 0 {
		matched := false
		for i, host := range r.NetworkAllow {
			if err := validateHost(host); err != nil {
				return fmt.Errorf("broker.recipes[%q].network_allow[%d]: %w", name, i, err)
			}
			if strings.EqualFold(host, u.Hostname()) {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("broker.recipes[%q]: URL host %q must match recipe.network_allow", name, u.Hostname())
		}
	}
	return nil
}

func validateNPMPublishRecipe(name string, r Recipe) error {
	if r.Risk == "allow" {
		return fmt.Errorf("broker.recipes[%q]: npm_publish cannot use risk allow", name)
	}
	if r.URL != "" {
		return fmt.Errorf("broker.recipes[%q]: npm_publish does not accept url", name)
	}
	if r.Header != "" {
		return fmt.Errorf("broker.recipes[%q]: npm_publish does not accept header", name)
	}
	if !validEnvName(r.BearerEnv) {
		return fmt.Errorf("broker.recipes[%q]: invalid bearer_env name", name)
	}
	if len(r.NetworkAllow) == 0 {
		return fmt.Errorf("broker.recipes[%q]: npm_publish requires network_allow", name)
	}
	for i, raw := range r.NetworkAllow {
		norm, err := NormalizeHTTPSRegistryURL(raw)
		if err != nil {
			return fmt.Errorf("broker.recipes[%q].network_allow[%d]: %w", name, i, err)
		}
		r.NetworkAllow[i] = norm
	}
	return nil
}

// NormalizeHTTPSRegistryURL validates and normalizes an HTTPS registry URL
// (stripping default :443 port and trailing path slashes).
func NormalizeHTTPSRegistryURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return "", fmt.Errorf("registry URL %q must be an HTTPS URL without userinfo, query, or fragment", raw)
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && port != "443" {
		host = host + ":" + port
	}
	u.Host = host
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

func validHTTPHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		isSym := strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c))
		if !isAlpha && !isDigit && !isSym {
			return false
		}
	}
	return true
}

// DenyMatches reports whether nameOrPath matches any rule in b.Deny.
func (b *Broker) DenyMatches(nameOrPath string) bool {
	if b == nil || nameOrPath == "" {
		return false
	}
	cleanTarget := filepath.Clean(nameOrPath)
	canonTarget := canonicalBestEffort(cleanTarget)
	baseTarget := filepath.Base(cleanTarget)
	for _, pattern := range b.Deny {
		if pattern == "" {
			continue
		}
		if pattern == nameOrPath || pattern == cleanTarget || pattern == canonTarget {
			return true
		}
		if filepath.IsAbs(pattern) {
			cleanPat := filepath.Clean(pattern)
			canonPat := canonicalBestEffort(cleanPat)
			if Within(cleanTarget, cleanPat) || Within(canonTarget, canonPat) {
				return true
			}
		}
		if ok, _ := filepath.Match(pattern, cleanTarget); ok {
			return true
		}
		if ok, _ := filepath.Match(pattern, canonTarget); ok {
			return true
		}
		if ok, _ := filepath.Match(pattern, baseTarget); ok {
			return true
		}
	}
	return false
}

// IsProtectedHostPath reports whether path targets a credential or sensitive
// host location (via IsProtectedSecretPath, canonical host paths, or
// extraBlockedDirs such as audit.StateDir() and the active policy file).
func IsProtectedHostPath(path string, extraBlockedDirs []string) bool {
	if path == "" {
		return true
	}
	expanded, err := expandTilde(path)
	if err != nil {
		return true
	}
	cleanRaw := filepath.Clean(expanded)
	if abs, err := filepath.Abs(cleanRaw); err == nil {
		cleanRaw = abs
	}
	canon := canonicalBestEffort(cleanRaw)

	if IsProtectedSecretPath(cleanRaw) || IsProtectedSecretPath(canon) {
		return true
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, rel := range []string{
			".gnupg",
			".netrc",
			filepath.Join(".config", "gh", "hosts.yml"),
		} {
			p := filepath.Join(home, rel)
			if matchesProtectedTarget(cleanRaw, canon, p) {
				return true
			}
		}
	}

	for _, sysPath := range []string{"/etc/shadow", "/etc/sudoers"} {
		if matchesProtectedTarget(cleanRaw, canon, sysPath) {
			return true
		}
	}

	for _, candidate := range []string{cleanRaw, canon} {
		slash := filepath.ToSlash(candidate)
		if ok, _ := filepath.Match("/proc/*/environ", slash); ok {
			return true
		}
	}

	for _, extra := range extraBlockedDirs {
		if extra == "" {
			continue
		}
		if matchesProtectedTarget(cleanRaw, canon, extra) {
			return true
		}
	}
	return false
}

func matchesProtectedTarget(cleanRaw, canon, blocked string) bool {
	cleanBlocked := filepath.Clean(blocked)
	if abs, err := filepath.Abs(cleanBlocked); err == nil {
		cleanBlocked = abs
	}
	canonBlocked := canonicalBestEffort(cleanBlocked)
	return Within(cleanRaw, cleanBlocked) ||
		Within(canon, cleanBlocked) ||
		Within(cleanRaw, canonBlocked) ||
		Within(canon, canonBlocked)
}

func canonicalBestEffort(path string) string {
	clean := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	var tail []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Clean(filepath.Join(parts...))
		}
		cur = parent
	}
}
