# Warden Client Proxy

`warden proxy` sits between an MCP client and an upstream server. It filters
tool calls, blocks payload patterns, restricts the stdio subprocess to
`env.allow`, and records every decision.

> **Boundary:** the proxy filters JSON-RPC messages and environment names. It
> does **not** sandbox the upstream's filesystem or network access. If the
> upstream process needs OS isolation, launch it under `warden run` or the
> [gateway](mcp-gateway.md) instead.

## Configure it

```yaml
# mcp-proxy-policy.yaml
mcp:
  # One of:
  #   "stdio:<command>"         local subprocess
  #   "https://host/path"       remote Streamable HTTP / SSE
  #   "http://127.0.0.1:PORT"   plain HTTP, loopback only
  upstream: "https://mcp.example.com/mcp"

  allow_tools: ["list_repositories", "get_file"]
  deny_patterns:
    - "ghp_[A-Za-z0-9]{36}"
    - "sk-[A-Za-z0-9]{48}"
  max_payload_kb: 1024
  audit_requests: false

env:
  allow: ["PATH", "HOME", "GITHUB_TOKEN"]
```

| Field | Effect |
|---|---|
| `upstream` | Required. Selects stdio, HTTPS, or loopback HTTP. |
| `allow_tools` | If present, every tool not listed is denied. |
| `deny_patterns` | Regexes blocked in either direction. |
| `max_payload_kb` | Caps message size to limit resource exhaustion. |
| `audit_requests` | Logs request bodies. May capture secrets; leave off by default. |

`env.allow` is the only sandbox section the proxy enforces for a stdio
subprocess. `filesystem` and `network` are not applied by the proxy itself.

## Start it

```bash
warden proxy --policy ./mcp-proxy-policy.yaml --listen 127.0.0.1:8765
```

Options:

```text
--policy <file>     proxy policy (required)
--listen <addr>     listen address (default: localhost:8765)
--upstream <url>    override the policy upstream
```

The listener speaks newline-delimited JSON-RPC over TCP, not HTTP. Point a
client at it through a stdio-to-TCP bridge, or send JSON-RPC lines directly:

```bash
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  timeout 2 bash -c 'cat > /dev/tcp/127.0.0.1/8765 & cat < /dev/tcp/127.0.0.1/8765'
```

## Transports

- **stdio** — spawns the upstream and relays stdin/stdout.
- **HTTPS / Streamable HTTP** — POSTs each message, relays SSE-framed
  responses and the server-to-client event stream. TLS 1.2+ is required.
- **Plain HTTP** — accepted only for loopback hosts, for local development.

`Mcp-Session-Id` from the initialize response is replayed on later requests, so
session-based servers keep one upstream session per client connection.

## Verify

```bash
warden logs --tail 20
warden logs | grep '"type":"mcp_proxy"'
```

Blocked messages return a JSON-RPC error (`-32001`) and are audited; nothing
blocked is forwarded. Interop was verified live against DeepWiki and Microsoft
Learn over HTTP/SSE, including session replay. GitHub's OAuth-protected
endpoint fails closed because the proxy does not mint tokens.

## Limits

- The stdio upstream runs unsandboxed on your host.
- The client-facing listener is custom JSON-RPC TCP, not a standard
  Streamable HTTP endpoint. Use `warden serve` for that.
- Authentication is pass-through. The proxy does not obtain or refresh OAuth
  credentials.
- `audit_requests: true` can write secrets to the audit log. Use it only with
  known-safe payloads.

For OS-level isolation, use [`warden run`](quickstart.md) or the
[MCP gateway](mcp-gateway.md). For policy fields, see the
[schema](schema.md).
