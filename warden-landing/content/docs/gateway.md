# Gateway Integration

Warden can wrap servers registered in a gateway or client config so each local
server runs sandboxed. The gateway keeps orchestrating; Warden becomes the spawn
prefix for every stdio entry.

## Supported configs

| Family | Shape |
|---|---|
| Claude-style JSON | `mcpServers` (or `servers`) with `command`, `args`, `env`, `cwd`; remote entries use `type`/`url` |
| Gateway YAML — upstreams | `upstreams: [{id, transport, command, args, env, endpoint}]` |
| Gateway YAML — backends | `backends: {name: {command, env, http_url}}` |

Only entries with a local command can be sandboxed. Remote entries (`endpoint`,
`http_url`, non-stdio transport) are skipped with a reason because there is no
local process to confine.

## Workflow

```bash
# 1. Generate deny-by-default policies; never overwrites
warden gateway init --config mcp.json --policies ./policies
warden gateway list --config mcp.json --policies ./policies

# 2. Widen grants per server (trace, then edit the policy)
warden trace -- /usr/bin/node ./server/dist/index.js
warden init --log <trace.jsonl> --output /tmp/starter.yaml

# 3a. Debug one server sandboxed
warden gateway run --config mcp.json --policies ./policies --server github

# 3b. Emit a wrapped gateway config
warden gateway wrap --config mcp.json --policies ./policies \
  --warden-bin /usr/local/bin/warden --output mcp.wrapped.json
```

Start the gateway against `mcp.wrapped.json` after step 3b.

## How `wrap` works

Each stdio command becomes:

```text
<warden-bin> run --policy <policies>/<name>.yaml -- <original command...>
```

The wrapped file keeps the original env **values**. At runtime the gateway passes
them to `warden run`, and Warden forwards only names in the policy's `env.allow`.
Policies never store secrets. `wrap` fails closed when a stdio server has no
policy; run `gateway init` first. Remote entries pass through untouched.

## Environment templates

- `${NAME}` — required; a missing variable is an error, never an empty secret.
- `${NAME:-default}` — optional fallback.

For `gateway run`, the existing process environment wins over the gateway
default, so `export GITHUB_TOKEN=...` overrides the file. For `wrap`, expansion
happens when the gateway spawns the server.

## Security notes

- Starter policies grant nothing: no paths, hosts, or env vars. Widen them
  deliberately after tracing.
- Only env names enter a policy; values stay in the gateway config and runtime.
- A missing policy, unknown `--server`, or remote `--server` is a hard error.
  Warden never runs that server unsandboxed.
