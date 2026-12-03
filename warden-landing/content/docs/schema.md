# Warden Policy Schema

The complete policy YAML schema. For a worked example, see
[Example Policies](examples.md).

## Top-level fields

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `command` | `[]string` | No* | From CLI `--` | Executable and arguments |
| `filesystem` | `Filesystem` | Yes | — | Read and write grants |
| `network` | `Network` | Yes | — | Egress allowlist |
| `env` | `Env` | Yes | — | Env names to forward |
| `limits` | `Limits` | No | No limits | Memory and time caps |
| `version` | `int` | No | Unversioned | `2` enables temporary grants and Install Guard settings |
| `temporary_grants` | sequence | No | — | Exact host or read-path grants with RFC 3339 expiry |
| `guard` | mapping | No | — | Install Guard requirements (version 2) |

\* A policy without `command` is valid if the CLI supplies it:
`warden run --policy <file> -- <cmd...>`. See the
[Install Guard guide](install-guard.md) for `guard`.

## `command`

```yaml
command: ["/usr/bin/node", "server.js"]
```

Prefer an absolute path: the sandbox binds its parent directory, so only that
path is guaranteed visible. `warden run` and `warden gateway run` also accept a
bare name (`npx`, `uvx`, `node`) and resolve it via `PATH`, failing closed when
not found. Later items are passed through as arguments; relative paths there
resolve against the policy file.

## `filesystem`

```yaml
filesystem:
  read: ["./data/cache"]
  write: ["./output"]
```

- `read` paths are mounted read-only; `write` paths read-write.
- Paths inside the runtime base (`/usr`, `/lib64`) cannot be granted write.
- A path in both lists becomes a single write grant at load time
  (`Normalize`); backends still reject ambiguous programmatic policies.

Validation: paths must resolve to absolute, non-empty paths; `/` is rejected;
relative paths resolve from the policy file's directory.

> **Enforced** on Linux: only granted paths are mounted, so everything else is
> absent inside the sandbox. Other backends apply the same grants through their
> own primitives.

## `network`

```yaml
network:
  allow:
    - "api.github.com"
    - "10.0.0.5"
```

Hostnames or IP literals only; ports are not part of the grant and the proxy
forwards all ports for an allowed host. Paths, query strings, fragments, and
colons (ports) are rejected. Hostnames are limited to 253 characters, with
1–63 character alphanumeric/hyphen labels; IPv6 literals use `net.ParseIP`.

> **Enforced** by the egress proxy on every backend. Linux has no default route;
> macOS denies all network except loopback to the proxy bridge; Docker runs with
> `--network none`. DNS runs only after the allowlist check.
> See [Architecture](architecture.md#egress-proxy).

## `env`

```yaml
env:
  allow: ["GITHUB_TOKEN", "NODE_ENV"]
```

Only names are stored; values come from the parent at runtime. An empty list
produces an empty environment. Names must be non-empty and cannot contain
spaces, tabs, newlines, or `=`.

> **Enforced** on all platforms: `envfilter.Filter` selects only the listed
> names from `os.Environ()` before spawning.

Passing `HOME` exposes your real home directory; combined with a read grant for
`~/.ssh` it leaks SSH keys. See [Security](security.md).

## `limits`

```yaml
limits:
  memory_mb: 512
  timeout_s: 300
```

| Field | Type | Default | Meaning |
|---|---|---|---|
| `memory_mb` | int | `0` (none) | Resident memory cap for the process tree, sampled every 25 ms |
| `timeout_s` | int | `0` (none) | Wall-clock timeout |

Values must not be negative or overflow their conversions. On breach Warden sends
SIGTERM, then SIGKILL after 750 ms, and logs a `limit` event.

> **Enforced** on Linux. Other backends vary, so verify with
> `warden doctor --prove`. No platform throttles CPU.

## Related

- [Writing a policy](write-policy.md) — build one step by step.
- [Security](security.md) — what each field does and does not guarantee.
- [Platform support](testing-platforms.md) — per-backend enforcement.
