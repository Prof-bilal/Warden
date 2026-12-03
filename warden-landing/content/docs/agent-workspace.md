# Protect an AI coding agent

`warden agent` gives a coding tool a temporary, sanitized copy of your project.
The agent can inspect and edit files, but declared credentials stay hidden. You
review the proposed changes before anything is written back.

Use it when a project contains API keys, deployment credentials, or sensitive
configuration that the agent should not see.

## Workflow

1. Warden copies the project into a temporary workspace.
2. Selected environment values and file fields become opaque placeholders.
3. The agent works inside that copy.
4. Warden checks that protected placeholders were not changed or moved.
5. You review the diff and type `apply` to update the real files.

If the agent fails, the review is rejected, or validation fails, the host
workspace is unchanged.

The copy contains `.warden/NOTICE.md` and `.warden/manifest.json`, which list
protected names without values. Warden cannot force an agent to read them.

## Write a policy

Keep the policy outside the project. Filesystem grants and `agent.workspace`
resolve from the policy file; redaction paths resolve inside the workspace.

```yaml
filesystem:
  write: [./project]
network:
  allow: []
env:
  allow: [PATH, TERM, LANG]

agent:
  workspace: ./project
  redaction:
    apply: review
    env:
      - OPENAI_API_KEY
      - AWS_SECRET_ACCESS_KEY
    files:
      - path: .env
        format: dotenv
        fields: [OPENAI_API_KEY, DATABASE_URL]
      - path: config.json
        format: json
        fields: [/credentials/api_key]
```

Agent mode requires exactly one filesystem grant, and it must equal
`agent.workspace`. Use `read` for inspection only, `write` when the agent should
propose edits.

## Run it

```sh
warden agent --policy /path/to/policy.yaml -- claude
warden agent --policy /path/to/policy.yaml -- codex
warden agent --policy /path/to/policy.yaml -- opencode run "Inspect the project"
```

The executable, its runtime, and its provider hosts must be available under the
policy. Network is denied by default, so add only the provider hosts needed.

## Protected formats

Warden supports `dotenv` variable names, `json` JSON Pointers such as
`/credentials/api_key`, and exact object/table paths in `yaml` and `toml`.

Selectors must exist and hold non-empty strings; arrays cannot be selectors.
There is no automatic secret scanner: declare each field and env name yourself.
Unselected content stays visible, and a copy of the same secret in another file
needs its own selector. Hard-denied files remain unavailable, not sanitized.

## Review and apply

After the agent exits, Warden shows a sanitized diff and asks:

```text
Apply the reviewed changes, preserving protected values?
Type apply to continue.
```

Before applying, Warden re-checks the originals. Concurrent edits, changed
projections, placeholder tampering, parse errors, and unsafe file operations
reject the apply. Protected values are restored from the host originals.

## Fixed credential requests

A `secret_exec` profile lets the agent make a small, fixed HTTPS GET without
receiving the credential. The policy controls the URL, method, host, and token:

```yaml
network:
  allow: [api.github.com]

agent:
  workspace: ./project
  redaction:
    apply: review
    env: [GITHUB_TOKEN]
  secret_exec:
    profiles:
      github-user:
        url: https://api.github.com/user
        env: GITHUB_TOKEN
```

The human approves the profile before the session; the agent can request only
that name with `warden agent exec --profile github-user`. It cannot change the
URL, body, or credential. Use a narrowly scoped token.

## Platform behavior and limits

- Linux uses bwrap; macOS uses Seatbelt; Windows uses AppContainer with WFP.
- Docker projection is refused for this workflow.
- Symlinks, hardlinks, special files, and unsafe workspace roots are refused.
- Files are capped at 8 MiB; the workspace at 256 MiB.
- New files in existing directories are supported; deletion, directory
  creation, and rename are not applied.
- Git metadata and existing `.warden` content are excluded.
- Multi-file updates are not crash-atomic; later failed writes are rolled back
  when possible.
- Abrupt termination can leave sanitized temp copies, but original values are
  not deliberately written there.

This is a process and file boundary. It does not make an untrusted model
trustworthy, and it cannot protect content already exposed in the model context
or through an unsandboxed IDE integration.

## Verify

```sh
go test ./internal/agentworkspace ./internal/policy
```

Tests cover projection, protected edits, review, apply, rollback, and unsafe
files. Linux CI also runs the native boundary test when
`WARDEN_REQUIRE_AGENT_E2E=1`. Use fake credentials in every test.
