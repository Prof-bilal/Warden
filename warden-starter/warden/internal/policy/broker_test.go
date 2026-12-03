package policy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func validAgentBrokerYAML(extraBroker string) []byte {
	return []byte("version: 2\n" +
		"filesystem:\n" +
		"  write: [/tmp/proj]\n" +
		"agent:\n" +
		"  workspace: /tmp/proj\n" +
		"  redaction:\n" +
		"    env: [API_KEY]\n" +
		"broker:\n" +
		extraBroker)
}

func TestBrokerParseDefaultsAndKnownFields(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "policy.yaml")
	outsideTarget := filepath.Join(dir, "logs", "app.log")

	data := []byte(`version: 2
filesystem:
  write: [/tmp/proj]
agent:
  workspace: /tmp/proj
  redaction:
    env: [API_KEY]
broker:
  recipes:
    gh_me:
      kind: http_get
      risk: allow
      url: https://api.github.com/user
      bearer_env: GH_TOKEN
      network_allow: [api.github.com]
    publish_pkg:
      kind: npm_publish
      risk: ask
      bearer_env: NPM_TOKEN
  outside_files:
    allow:
      app_log: ./logs/app.log
`)

	p, err := Parse(policyPath, data)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if p.Broker == nil {
		t.Fatal("expected p.Broker to be populated")
	}
	if p.Broker.ApprovalTimeoutS != DefaultBrokerApprovalTimeoutS {
		t.Fatalf("ApprovalTimeoutS = %d, want %d", p.Broker.ApprovalTimeoutS, DefaultBrokerApprovalTimeoutS)
	}
	if p.Broker.OutsideFiles.MaxBytes != DefaultOutsideMaxBytes ||
		p.Broker.OutsideFiles.MaxSessionBytes != DefaultOutsideMaxSessionBytes ||
		p.Broker.OutsideFiles.MaxSessionFiles != DefaultOutsideMaxSessionFiles {
		t.Fatalf("unexpected outside_files defaults: %+v", p.Broker.OutsideFiles)
	}
	if got := p.Broker.Recipes["gh_me"]; got.Header != "Authorization" || got.TimeoutS != DefaultBrokerRecipeTimeoutS {
		t.Fatalf("unexpected http_get defaults: %+v", got)
	}
	if got := p.Broker.Recipes["publish_pkg"]; len(got.NetworkAllow) != 1 || got.NetworkAllow[0] != DefaultNPMRegistryURL || got.TimeoutS != DefaultBrokerRecipeTimeoutS {
		t.Fatalf("unexpected npm_publish defaults: %+v", got)
	}
	if got := p.Broker.OutsideFiles.Allow["app_log"]; got != outsideTarget {
		t.Fatalf("resolved alias = %q, want %q", got, outsideTarget)
	}

	// Unknown field rejected by KnownFields(true).
	unknownData := validAgentBrokerYAML("  unknown_field: true\n")
	if _, err := Parse(policyPath, unknownData); err == nil {
		t.Fatal("expected KnownFields error for unknown broker field")
	}
}

func TestBrokerRequiresAgent(t *testing.T) {
	data := []byte(`version: 2
filesystem:
  read: [/tmp/proj]
broker:
  recipes:
    r:
      kind: http_get
      risk: allow
      url: https://api.example.com/v1
      bearer_env: TOK
`)
	if _, err := Parse("/tmp/policy.yaml", data); err == nil {
		t.Fatal("expected error when broker is set without agent")
	}
}

func TestBrokerValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "missing risk",
			yaml: "  recipes:\n    r:\n      kind: http_get\n      url: https://api.example.com/v1\n      bearer_env: TOK\n",
		},
		{
			name: "invalid recipe name",
			yaml: "  recipes:\n    bad/name:\n      kind: http_get\n      risk: allow\n      url: https://api.example.com/v1\n      bearer_env: TOK\n",
		},
		{
			name: "http_get non-https",
			yaml: "  recipes:\n    r:\n      kind: http_get\n      risk: allow\n      url: http://api.example.com/v1\n      bearer_env: TOK\n",
		},
		{
			name: "http_get query rejected",
			yaml: "  recipes:\n    r:\n      kind: http_get\n      risk: allow\n      url: https://api.example.com/v1?x=1\n      bearer_env: TOK\n",
		},
		{
			name: "http_get header CRLF",
			yaml: "  recipes:\n    r:\n      kind: http_get\n      risk: allow\n      url: https://api.example.com/v1\n      header: \"X-Bad: 1\"\n      bearer_env: TOK\n",
		},
		{
			name: "http_get network_allow mismatch",
			yaml: "  recipes:\n    r:\n      kind: http_get\n      risk: allow\n      url: https://api.example.com/v1\n      bearer_env: TOK\n      network_allow: [other.example.com]\n",
		},
		{
			name: "npm_publish risk allow disallowed",
			yaml: "  recipes:\n    p:\n      kind: npm_publish\n      risk: allow\n      bearer_env: NPM_TOKEN\n",
		},
		{
			name: "npm_publish rejects url",
			yaml: "  recipes:\n    p:\n      kind: npm_publish\n      risk: ask\n      url: https://registry.npmjs.org\n      bearer_env: NPM_TOKEN\n",
		},
		{
			name: "npm_publish rejects header",
			yaml: "  recipes:\n    p:\n      kind: npm_publish\n      risk: ask\n      header: Authorization\n      bearer_env: NPM_TOKEN\n",
		},
		{
			name: "npm_publish non-https registry",
			yaml: "  recipes:\n    p:\n      kind: npm_publish\n      risk: ask\n      bearer_env: NPM_TOKEN\n      network_allow: [http://registry.npmjs.org]\n",
		},
		{
			name: "unknown kind",
			yaml: "  recipes:\n    c:\n      kind: command\n      risk: ask\n",
		},
		{
			name: "negative approval timeout",
			yaml: "  approval_timeout_s: -1\n",
		},
		{
			name: "negative max_bytes",
			yaml: "  outside_files:\n    max_bytes: -5\n",
		},
		{
			name: "max_bytes exceeds max_session_bytes",
			yaml: "  outside_files:\n    max_bytes: 100\n    max_session_bytes: 50\n",
		},
		{
			name: "invalid outside_files alias",
			yaml: "  outside_files:\n    allow:\n      ../escape: /var/log/app.log\n",
		},
		{
			name: "protected outside_files target tilde gnupg",
			yaml: "  outside_files:\n    allow:\n      gpg: ~/.gnupg/secring.gpg\n",
		},
		{
			name: "protected outside_files target etc shadow",
			yaml: "  outside_files:\n    allow:\n      shadow: /etc/shadow\n",
		},
		{
			name: "outside_files blocked by broker.deny",
			yaml: "  deny: [/var/log/private/*]\n  outside_files:\n    allow:\n      priv: /var/log/private/app.log\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse("/tmp/policy.yaml", validAgentBrokerYAML(tc.yaml)); err == nil {
				t.Fatalf("expected validation error for case %q", tc.name)
			}
		})
	}
}

func TestBrokerDenyMatchesAndProtectedHostPaths(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	policyFile := filepath.Join(dir, "policy.yaml")

	b := &Broker{Deny: []string{"npm_pub", "*.secret", filepath.Join(dir, "blocked")}}
	if !b.DenyMatches("npm_pub") {
		t.Fatal("expected exact recipe deny match")
	}
	if !b.DenyMatches("/var/tmp/foo.secret") {
		t.Fatal("expected basename glob deny match")
	}
	if !b.DenyMatches(filepath.Join(dir, "blocked", "nested.txt")) {
		t.Fatal("expected subtree deny match")
	}
	if b.DenyMatches("/var/log/nginx/error.log") {
		t.Fatal("unexpected deny match for allowed path")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	protected := []string{
		"",
		"~/.gnupg/pubring.kbx",
		"~/.netrc",
		"~/.config/gh/hosts.yml",
		filepath.Join(home, ".ssh", "id_rsa"),
		filepath.Join(stateDir, "sessions", "abc.json"),
		policyFile,
	}
	if runtime.GOOS != "windows" {
		protected = append(protected, "/etc/shadow", "/etc/sudoers", "/proc/123/environ")
	}
	for _, p := range protected {
		if !IsProtectedHostPath(p, []string{stateDir, policyFile}) {
			t.Errorf("expected protected host path for %q", p)
		}
	}

	// Symlink pointing to a protected file must be caught canonically.
	linkPath := filepath.Join(dir, "harmless.txt")
	targetSecret := filepath.Join(dir, ".env")
	if err := os.WriteFile(targetSecret, []byte("SECRET=1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetSecret, linkPath); err == nil {
		if !IsProtectedHostPath(linkPath, nil) {
			t.Errorf("expected symlink %q -> %q to be protected", linkPath, targetSecret)
		}
	}

	allowed := filepath.Join(dir, "app.log")
	if IsProtectedHostPath(allowed, []string{stateDir, policyFile}) {
		t.Errorf("unexpected protected rejection for %q", allowed)
	}
}

func TestBrokerResolvePathsKeepsDenyGlobsAndExpandsPaths(t *testing.T) {
	dir := t.TempDir()
	p := Policy{
		Filesystem: Filesystem{Write: []string{dir}},
		Agent:      &Agent{Workspace: dir},
		Broker: &Broker{
			Deny: []string{"npm_pub", "*.key", "./sub/secret.txt", "~/private.txt"},
			OutsideFiles: OutsideFiles{
				Allow: map[string]string{"app": "./logs/app.log"},
			},
		},
	}
	if err := p.ResolvePaths(dir); err != nil {
		t.Fatalf("ResolvePaths failed: %v", err)
	}
	if p.Broker.Deny[0] != "npm_pub" || p.Broker.Deny[1] != "*.key" {
		t.Fatalf("expected non-path deny rules untouched, got %v", p.Broker.Deny)
	}
	if p.Broker.Deny[2] != filepath.Join(dir, "sub", "secret.txt") {
		t.Fatalf("expected relative path deny resolved, got %q", p.Broker.Deny[2])
	}
	if !strings.HasSuffix(p.Broker.Deny[3], "private.txt") || strings.Contains(p.Broker.Deny[3], "~") {
		t.Fatalf("expected tilde path expanded, got %q", p.Broker.Deny[3])
	}
}

func TestBrokerAndSecretExecCoexistence(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "proj")
	data := []byte("version: 2\n" +
		"filesystem:\n" +
		"  write: [" + proj + "]\n" +
		"network:\n" +
		"  allow: [api.github.com]\n" +
		"agent:\n" +
		"  workspace: " + proj + "\n" +
		"  secret_exec:\n" +
		"    profiles:\n" +
		"      gh:\n" +
		"        url: https://api.github.com/user\n" +
		"        env: GH_TOKEN\n" +
		"broker:\n" +
		"  recipes:\n" +
		"    npm_pub:\n" +
		"      kind: npm_publish\n" +
		"      risk: ask\n" +
		"      bearer_env: NPM_TOKEN\n")
	p, err := Parse(filepath.Join(dir, "policy.yaml"), data)
	if err != nil {
		t.Fatalf("expected SecretExec and Broker coexistence to parse/validate, got: %v", err)
	}
	if len(p.Agent.SecretExec.Profiles) != 1 || len(p.Broker.Recipes) != 1 {
		t.Fatalf("unexpected coexistence state: %+v %+v", p.Agent.SecretExec, p.Broker)
	}
}
