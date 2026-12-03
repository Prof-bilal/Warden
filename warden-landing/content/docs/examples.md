# Example Warden Policies

Start from a policy that already matches your server, then adjust the `command`
path, grants, and env names for your machine. Relative paths resolve against the
policy file's own directory, not your shell's current working directory.

> **Faster path:** run `warden trace -- <server-command>` to see what the server
> actually touches, then `warden init` to generate a conservative policy. Review
> and tighten the generated grants before using it.

## Tested examples

These policies are pinned as regression fixtures and reproduced in full on their
own pages:

| Server | What it covers | Policy |
|---|---|---|
| Filesystem | Local reads, no network, no env | [Filesystem](policy-filesystem.md) |
| GitHub | `api.github.com` plus `GITHUB_TOKEN` | [GitHub](policy-github.md) |
| Slack | Slack API and web UI | [Slack](policy-slack.md) |
| PostgreSQL | Database connections and `.pgpass` | [PostgreSQL](policy-postgres.md) |
| Brave Search | Search API only | [Brave Search](policy-brave.md) |

SQLite, Google Drive, and Notion also have full policies in their guides. For any
other server, use the starter below and the [Schema Reference](schema.md).

## Starter policy

A deny-by-default policy for a local filesystem MCP server:

```yaml
command: ["/usr/bin/node", "./server/dist/index.js"]

filesystem:
  read:
    - "./data"
  write: []

network:
  allow: []

env:
  allow: []

limits:
  memory_mb: 128
  timeout_s: 60
```

What each part does:

- **`command`** — the executable must be an absolute path. Warden bind-mounts
  only the paths you list, so a bare name like `node` would resolve nowhere.
- **`filesystem`** — only listed paths are visible. A write grant already
  includes reads underneath it, so listing the same directory in both is
  redundant. `write: []` means read-only.
- **`network`** — a new namespace with no external route. Bare hostnames or IP
  literals only; ports, paths, URLs, and wildcards are rejected.
- **`env`** — only the listed names are forwarded from the parent shell. Values
  are never stored in the policy.
- **`limits`** — memory and wall-clock caps. Keep them set in CI. Enforcement
  differs by backend; see [Cross-Platform Testing](testing-platforms.md).

Empty lists are not the same as omitting a key. `network.allow: []` and
`env.allow: []` explicitly deny everything, while an omitted field falls back to
its default.

## Common mistakes

- Granting the whole home directory or project root. Grant the smallest
  directory the server needs, and never combine `HOME` with a broad read grant
  such as `~/.ssh` (see [Security Review](security.md#threats-and-controls)).
- Putting secrets in the policy. Env values are set in your shell; the policy
  only lists names.
- Assuming limits behave the same on every platform. They are enforced on Linux
  and backend-dependent elsewhere; no backend throttles CPU.
- Adding a hostname wildcard for convenience. List each host explicitly.

## Next steps

- [Compatibility](compatibility.md) — 18 tested servers with grants that work.
- [Schema Reference](schema.md) — every field, type, and default.
- [Writing a Policy](write-policy.md) — build one from scratch, step by step.
- [Security Review](security.md) — what each control does and does not prove.
