# Policy Schema Reference

This document describes the complete policy YAML schema used by Warden.
See [Example Policies](examples.md#comprehensive-reference) for a
fully-worked example.

## Top-level fields

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `command` | `[]string` | No* | CLI-specified via `--` | How to start the sandboxed process. If omitted, you must supply the command after `--` on the CLI. |
| `filesystem` | `Filesystem` | Yes || Filesystem access grants. |
| `network` | `Network` | Yes || Network egress allowlist. |
| `env` | `Env` | Yes || Environment variable passthrough list. |
| `limits` | `Limits` | No || Resource limits enforced on Linux. |
| `version` | `int` | No | Unversioned | Use `2` with temporary grants or Install Guard settings. Unversioned policies and version 1 still load. |
| `temporary_grants` | sequence | No || Exact host or read-path grants with an RFC 3339 expiration. |
| `guard` | mapping | No || Additional requirements for `warden guard` in version 2. |

\* A policy file without `command:` is valid as long as the CLI supplies the
command via `warden run --policy <file> -- <cmd...>`.

## `guard`

```yaml
version: 2
guard:
  minimum_release_age: 72h
  strict: true
```

Pass the policy to `warden guard npm install` or `warden guard pip install`
with `--policy <file>`. The cooldown uses the greater of the optional
nonnegative policy duration and the configured user cooldown. Strict metadata
checks apply if the policy, user configuration, or CLI requests them.
Script allowlists come from user configuration. A cooldown override requires
an explicit, audited `--override-age` for each invocation.

## `command`

```yaml
command: ["/usr/bin/node", "server.js"]
```

The executable should be an **absolute path** inside the sandboxthe sandbox
binds the parent directory read-only, so only an absolute path is guaranteed
visible. For convenience, `warden run` (and `warden gateway run`) also accept
a bare name on `PATH` (`npx`, `uvx`, `node`) and resolve it via `LookPath` at
launch, failing closed when the name is not found. Prefer the absolute path
in checked-in policies so the grant is explicit and reproducible.

Values after the executable are passed as-isrelative paths here are
resolved against the policy file's directory by `ResolvePaths`.

## `filesystem`

```yaml
filesystem:
  read: ["./data/cache"]
  write: ["./output"]
```

Each entry is a path (relative to the policy file, resolved by
`ResolvePaths`). After resolution:

- `read` paths are bind-mounted **read-only**.
- `write` paths are bind-mounted **read-write**.
- Paths inside the runtime base (`/usr`, `/lib64`) cannot be granted write —
  that would make part of the system writable and widen the sandbox.
- A path listed in both `read` and `write` is coalesced to a single `write`
  grant at load time (`Normalize`), since a write grant already subsumes
  reads underneath it. The backends keep a fail-closed ambiguity check for
  policies constructed programmatically without going through `Load`.

**Validation rules:**

- Paths must not be empty.
- After resolution, paths must be absolute.
- Paths resolving to the filesystem root (`/`) are rejected.
- Relative paths are resolved against the directory containing the policy
  file, not the current working directory.

> **Enforced**Yes. The Linux (bwrap) backend mounts only these paths;
> everything else is invisible to the sandboxed process.

## `network`

```yaml
network:
  allow:
    - "api.github.com"
    - "10.0.0.5"
```

A list of hostnames or IP literals the sandboxed process may reach. Ports
are **not** part of the grantthe egress proxy forwards all ports for an
allowlisted host.

**Validation rules:**

- Entries must not be empty.
- Must be a bare hostname or IP literalpaths (`/foo`), query strings
  (`?q=1`), fragments (`#anchor`), and colons (interpreted as ports) are
  rejected.
- Hostnames must not exceed 253 characters; each label must be 1–63 chars,
  alphanumeric or hyphen, and must not start or end with a hyphen.
- IPv6 literals are accepted via `net.ParseIP`.

> **Enforced**Linux only. The sandbox gets a private network namespace
> with no default route; all external traffic goes through the egress proxy
> which checks this allowlist. On macOS the Seatbelt backend denies all
> network except loopback to the proxy bridge; the proxy enforces the list.
> Docker runs with `--network none` and similarly uses the proxy bridge.

See [Architecture – Egress Proxy](architecture.md#egress-proxy-architecture) for the
proxy design.

## `env`

```yaml
env:
  allow:
    - "GITHUB_TOKEN"
    - "NODE_ENV"
```

A list of environment variable **names** to forward from the parent process.
Values are **never** stored in the policy filethey are read from the
parent at runtime. An empty allowlist results in an empty environment for the
sandboxed process.

**Validation rules:**

- Variable names must not be empty.
- Names must not contain spaces, tabs, newlines, or `=` characters.

> **Enforced**All platforms. `envfilter.Filter` selects only the
> allowlisted names from `os.Environ()` before spawning the child.

> **Security note:** If you pass `HOME` through `env.allow`, the sandboxed
> process sees your real home directory. Combined with a `filesystem.read`
> grant for `~/.ssh`, this leaks your SSH keys. See [Security Review](security.md) for details.

## `limits`

```yaml
limits:
  memory_mb: 512
  timeout_s: 300
  pids_max: 256
  cpu_quota_pct: 0
  tmpfs_mb: 64
```

| Sub-field | Type | Required | Default | Description |
|---|---|---|---|---|
| `memory_mb` | `int` | No | `0` (no limit) | Hard memory cap for the whole sandbox cgroup. On Linux it maps to cgroup v2 `MemoryMax`, with `MemoryHigh` at 85%. |
| `timeout_s` | `int` | No | `0` (no limit) | Wall-clock timeout supervised by Warden. |
| `pids_max` | `int` | No | `256` | Maximum tasks/processes in the sandbox cgroup (`pids.max`; `TasksMax` in a systemd scope). |
| `cpu_quota_pct` | `int` | No | `0` (disabled) | Optional CPU bandwidth limit as a percentage of one CPU (`CPUQuota`). |
| `tmpfs_mb` | `int` | No | `64` | Size of the sandbox `/tmp` tmpfs in MB; passed as `--size` to bubblewrap. |

**Validation rules:**

- Values must not be negative.
- `memory_mb`, `tmpfs_mb`, and `pids_max` must not overflow when converted.
- `cpu_quota_pct` must not exceed 10000.
- `timeout_s` must not overflow a `time.Duration`.

> **Enforced**Linux (bwrap) backend. macOS and Docker backends do not
> currently enforce these limits; the values are parsed for schema
> compatibility. For interactive `warden agent` sessions with `broker:` `ask`
> rules, set `limits.timeout_s: 0` so approval waits do not hit a wall-clock
> timeout.

## `broker` (with `agent`)

```yaml
broker:
  approval_timeout_s: 120
  deny:
    - "*.secret"
  recipes:
    github_me:
      kind: http_get
      risk: allow
      url: https://api.github.com/user
      header: Authorization
      bearer_env: GITHUB_TOKEN
      network_allow: [api.github.com]
      timeout_s: 60
    publish_pkg:
      kind: npm_publish
      risk: ask
      bearer_env: NPM_TOKEN
      network_allow: [https://registry.npmjs.org]
      timeout_s: 60
  outside_files:
    allow:
      app_log: /var/log/app.log
    ask_arbitrary: false
    max_bytes: 8388608
    max_session_bytes: 67108864
    max_session_files: 32
```

| Sub-field | Type | Default | Description |
|---|---|---|---|
| `approval_timeout_s` | `int` | `120` | Seconds before an attached `warden console` prompt expires. |
| `deny` | `[]string` | `[]` | Recipe names, path prefixes, or globs evaluated before `allow`/`ask`. |
| `recipes.<name>.kind` | `string` | Required | `http_get` or `npm_publish`. |
| `recipes.<name>.risk` | `string` | Required | `allow`, `ask`, or `deny` (`npm_publish` rejects `allow`). |
| `recipes.<name>.url` | `string` | — | Fixed HTTPS URL for `http_get` (no query/fragment/userinfo). |
| `recipes.<name>.header` | `string` | `Authorization` | HTTP header receiving `Bearer <token>` (`Authorization`) or raw token (`http_get` only). |
| `recipes.<name>.bearer_env` | `string` | Required | Host environment variable name holding the secret token. |
| `recipes.<name>.network_allow` | `[]string` | `["https://registry.npmjs.org"]` (`npm_publish`) | Allowed hostnames (`http_get`) or HTTPS registry URLs (`npm_publish`). |
| `recipes.<name>.timeout_s` | `int` | `60` | Per-execution timeout in seconds. |
| `outside_files.allow` | `map[string]string` | `{}` | Pre-approved `alias: host_path` entries (Tier-1 `allow`). |
| `outside_files.ask_arbitrary` | `bool` | `false` | Prompt `warden console` for unaliased absolute paths outside protected stores. |
| `outside_files.max_bytes` | `int64` | `8388608` | Per-file snapshot limit in bytes. |
| `outside_files.max_session_bytes` | `int64` | `67108864` | Total `.warden/outside/` snapshot byte limit per session. |
| `outside_files.max_session_files` | `int` | `32` | Maximum `.warden/outside/` snapshot files per session. |

## Cross-reference

- For a complete working policy, see [Example Policies](examples.md).
- For backend-specific enforcement details, see [Architecture – Sandbox Backends](architecture.md#backend-selection).
- For security implications of each section, see [Security Review](security.md).
