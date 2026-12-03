# Write a Policy

A Warden policy is denial by default. You declare three allowlists — files,
hosts, and environment variable names — plus the command to run and optional
resource limits. Everything you do not list is unavailable.

## Minimal policy

```yaml
command: ["/usr/bin/node", "./server/dist/index.js"]

filesystem:
  read: ["./data"]
  write: []

network:
  allow: ["api.example.com"]

env:
  allow: ["API_KEY"]

limits:
  memory_mb: 128
  timeout_s: 60
```

Relative paths resolve against the policy file's directory, not your shell.

## 1. `command`

```yaml
command: ["/usr/bin/node", "./server/dist/index.js"]
```

The first element is the executable; the rest are arguments. Prefer an absolute
path in a checked-in policy. Bare names (`node`, `npx`) resolve through `PATH`
and fail closed when they cannot be found.

## 2. `filesystem`

```yaml
filesystem:
  read: ["./data", "./config"]
  write: ["./output"]
```

- `read` mounts read-only. `write` mounts read-write and already includes reads.
- An unlisted path is not granted; on Linux it is not mounted at all.
- Grant the smallest directories the server needs, never the whole home or
  project root.

| Goal | `read` | `write` |
|---|---|---|
| Cache only | `[]` | `["./cache"]` |
| Read-only data | `["./data"]` | `[]` |
| Read and write | `["./data"]` | `["./output"]` |

## 3. `network`

```yaml
network:
  allow: ["api.github.com", "api.slack.com"]
```

Bare hostnames or IP literals only. Ports, paths, URLs, and wildcards are
rejected; list each host. DNS for unlisted hosts is blocked. `[]` means no
network.

## 4. `env`

```yaml
env:
  allow: ["GITHUB_TOKEN", "NODE_ENV", "HOME"]
```

Only names are stored; values come from the parent shell at runtime. `[]` means
an empty environment. Do not pair `HOME` with a broad read grant such as
`~/.ssh`.

## 5. `limits`

```yaml
limits:
  memory_mb: 512
  timeout_s: 300
```

`0` or omitted disables a limit. Memory and time are enforced on Linux; other
backends vary, so verify on the machine you deploy to. No backend throttles CPU.
See [Platform Support](testing-platforms.md).

## Validate and run

```bash
warden run --dry-run --policy ./policy.yaml   # parse, print, do not launch
warden run --policy ./policy.yaml
warden logs --tail 50                    # what was allowed or denied
```

If the server needs more, `warden logs` names the denied resource, and you add
exactly that grant. Do not widen a whole directory to fix one file.

## Generate a starting point

```bash
warden trace -- node server.js   # unsandboxed: records what the server touches
warden init                      # writes policy.yaml; refuses to overwrite
```

`init` only turns successful observed accesses into grants. Review the result and
remove anything broader than necessary before the first sandboxed run.

## Common mistakes

| Mistake | Fix |
|---|---|
| Same path in `read` and `write` | Keep it only under `write` |
| `HOME` plus `~/.ssh` read | Grant neither, or only what the server needs |
| Wildcard host | List each hostname |
| Bare executable in a shared policy | Use an absolute path |
| No limits in CI | Set `memory_mb` and `timeout_s` |

## Next steps

- [Example policies](examples.md) — tested starters for common servers.
- [Server guides](policy-filesystem.md) — exact grants for each supported server.
- [Schema reference](schema.md) — every field and default.
- [Security review](security.md) — what the policy does and does not prove.
