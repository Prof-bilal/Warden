# MCP gateway for agents and SDKs

In the 0.2.0 beta and newer (`npm install -g warden-sandbox-cli@beta`).
`connect` speaks newline-delimited stdio; `serve` exposes authenticated
Streamable HTTP at `/mcp`. Both are separate from the legacy `proxy` command,
which uses a custom TCP listener.

## Supported boundary

The gateway implements a **2025-11-25 request/response subset**: initialization,
ping, tool discovery and calls, exact resource reads, and prompt retrieval.
Discovery is filtered; empty allowlists deny. Unsupported methods return
correlated JSON-RPC errors rather than bypassing the filter.

Dynamic lists, pagination, subscriptions, tasks, sampling, elicitation, roots,
and 2026-07-28/MRTR are refused. If a client requests another version, Warden
offers 2025-11-25 and the client must accept it before `initialized`. Every HTTP
session request must send `MCP-Protocol-Version: 2025-11-25`. This is not full
protocol conformance; clients that cannot use this version cannot connect.

Local servers launch through a digest-pinned `warden run` with the reviewed
policy; missing enforcement stops the launch. Remote servers get filtered
requests, but their process and filesystem cannot be sandboxed.

One gateway instance has one policy and one upstream credential context. Use
separate instances for different policies or providers. Authentication does not
create permissions.

## Rules

```json
{
  "version": 1,
  "tools": {
    "read_text_file": {
      "arguments": {"/path": ["/selected/hello.txt"]}
    }
  },
  "resources": [],
  "prompts": [],
  "max_bytes": 1048576,
  "timeout_seconds": 60
}
```

Argument keys are JSON Pointers with exact allowed string values. Missing,
non-string, or different values deny the call; this is not a path-pattern
language. Resource URIs and prompt names are exact list entries.

Add `definition_sha256` to pin a tool's whole definition. Save the tool object,
then hash it with:

```bash
warden creator definition-hash --manifest tool-definition.json
```

That hashes sorted keys while preserving number precision. Warden refreshes
discovery before calls and rejects changed pinned definitions; unpinned
definitions remain an explicit review limitation.

## Run it

```bash
warden connect --rules /absolute/rules.json --policy /absolute/policy.yaml \
  -- /absolute/node /prepared/server/dist/index.js

warden serve --rules /absolute/rules.json --policy /absolute/policy.yaml \
  --token-env WARDEN_GATEWAY_TOKEN --listen 127.0.0.1:8788 \
  --control-file /private/control.json \
  -- /absolute/node /prepared/server/dist/index.js

warden stop --control-file /private/control.json
```

Set the token in the environment (random, at least 32 characters) and send it as
a bearer header. Never put tokens in URLs, arguments, or rules.

Sessions are random, bound to the authenticated principal, capped at four per
principal and 32 total, with a 15-minute idle expiry. The listener binds numeric
loopback only; browser origins are denied unless listed with
`--origins https://trusted.example`, and the Host/authority is checked.

Timeouts and disconnects cancel requests. For local work Warden kills that
connection's process group; other sessions continue. A stdio cancellation closes
that connection. Remote cancellation cannot undo completed provider-side effects.
Native Windows cancellation still needs live platform testing.

## Remote upstreams

```bash
warden serve --rules rules.json \
  --upstream https://provider.example/mcp \
  --upstream-token-env PROVIDER_TOKEN \
  --token-env WARDEN_GATEWAY_TOKEN
```

Downstream tokens are never forwarded upstream, and local policies cannot grant
gateway credential env names to their server. Remote endpoints must use HTTPS,
reject embedded credentials and query strings, reject redirects, and resolve to
checked public addresses on every dial. The checked IP is used while preserving
TLS hostname verification. Loopback testing needs an explicit numeric URL and
`--allow-loopback-upstream`. There is no remote metadata fetch, legacy HTTP+SSE
fallback, or shared session across clients.

## HTTPS and OAuth

Terminate TLS at your reverse proxy and forward to loopback, preserving Host,
bearer, and MCP headers. Set `--public-url https://gateway.example/mcp`. Never
expose the control file or make `/__warden/stop` public. Keep journals, control
credentials, and issuer keys outside grants, the executable directory, and
readable runtime paths.

For an existing OAuth issuer:

```bash
warden serve --rules rules.json --policy policy.yaml \
  --public-url https://gateway.example/mcp \
  --issuer https://issuer.example \
  --jwks-file /trusted/issuer-jwks.json -- /prepared/server
```

Warden publishes protected-resource metadata at
`/.well-known/oauth-protected-resource/mcp` and validates RS256 signatures,
issuer, exact resource audience, times, subject, and `mcp` scope from a trusted
local JWKS snapshot. Rotate the snapshot and restart. Token-env auth and OAuth are
mutually exclusive.

Warden is not an authorization server: there is no consent UI, dynamic client
registration, remote JWKS discovery, revocation, or upstream token exchange. Do
not advertise arbitrary provider compatibility based only on this verifier.

## SDK recipes

These follow current primary docs; they are recipes, not SDK certifications. Use
an absolute Warden path and structured arguments.

OpenAI Agents SDK:

```python
from agents.mcp import MCPServerStdio, MCPServerStreamableHttp
import os

local = MCPServerStdio(params={
    "command": "/absolute/warden",
    "args": ["connect", "--rules", "/absolute/rules.json",
             "--policy", "/absolute/policy.yaml", "--", "/prepared/server"]
})
remote = MCPServerStreamableHttp(params={
    "url": "https://gateway.example/mcp",
    "headers": {"Authorization": "Bearer " + os.environ["GATEWAY_TOKEN"]}
})
```

[OpenAI reference](https://openai.github.io/openai-agents-python/mcp/)

LangChain/LangGraph uses `MultiServerMCPClient` with `transport:
"streamable_http"`, the gateway URL, and the same bearer header
([reference](https://docs.langchain.com/oss/python/langchain/mcp)).

Pydantic AI uses `MCPServerStdio("/absolute/warden", args=[...])` with the same
`connect` arguments ([reference](https://pydantic.dev/docs/ai/mcp/client/)).

Cline reads `~/.cline/mcp.json`; the extension needs the file opened by Configure
MCP Servers. The `cline` adapter preserves auto-approval settings; `cascade`
requires an explicit active legacy `mcp_config.json`. Hosted agents need a
reachable HTTPS endpoint — localhost is not reachable from a cloud environment.
