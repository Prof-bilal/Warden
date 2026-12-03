# Warden Sandbox Architecture

How a request gets from an MCP client to a sandboxed server. For goals and
trade-offs, see the [design document](design.md).

## Request path

```text
MCP client ──stdio──▶ warden CLI ──▶ policy engine ──▶ sandbox backend
                                                          │
                                          spawns the MCP server process
                                                          │
                              network calls ──▶ loopback bridge ──▶ egress proxy
                                                          │
                                               audit log (JSONL)
```

The client sees ordinary stdio. Warden sits in the middle, loads the policy, and
hands the backend the mounts, network rules, and environment it needs.

## Backend selection

`warden run` prefers a native backend, falls back to Docker where supported, and
fails closed otherwise:

| OS | Preferred | Fallback |
|---|---|---|
| Linux | bubblewrap (`bwrap`) | Docker |
| macOS | Seatbelt (`sandbox-exec`) | Docker |
| Windows | AppContainer + WFP + ETW | Fail closed |
| Other | Docker | Fail closed |

Force one with `--backend linux|seatbelt|docker|windows`. Docker is never
preferred over a working native backend.

## What each backend does

**Linux (bwrap)** — isolates user, IPC, PID, and network namespaces; bind-mounts
`/usr` and `/lib64` read-only (both, even on merged-`/usr` systems), mounts
`/dev`, `/proc`, and a fresh tmpfs `/tmp`. Policy reads are `--ro-bind`, writes
are `--bind`. The proxy bridge runs on loopback and reaches the host proxy over a
bind-mounted Unix socket. `strace -f -e trace=%file,%network` records syscalls
outside the sandbox.

**macOS (Seatbelt)** — a generated profile denies filesystem and network by
default, then grants policy paths and loopback TCP to the proxy bridge. File
denials surface as `EPERM`; structured network events come from the egress
proxy.

**Docker** — runs the command with `--network none` and only policy-granted paths
mounted. The in-container bridge must be a Linux ELF binary; on macOS or Windows
set `WARDEN_DOCKER_BRIDGE`. Default image: `alpine:3.20`, override with
`WARDEN_DOCKER_IMAGE`.

**Windows (AppContainer)** — a LowBox token with DACL grants, per-run WFP rules
that permit only loopback to the proxy, a Job Object for process-tree limits, and
a real-time ETW session for file audit. If any primitive fails to install, Warden
refuses to run. WFP and ETW require an elevated process.

## Policy flow

```text
Load (KnownFields) → ResolvePaths → Validate → ResolveCommand → backend args → spawn
```

Unknown YAML keys are rejected, so a typo fails closed instead of being silently
ignored. Relative filesystem paths resolve against the policy file's directory.

## Egress proxy

The proxy is the only route out of the sandbox:

1. The sandbox has a private network namespace with no default route.
   `HTTP_PROXY`, `HTTPS_PROXY`, and `ALL_PROXY` point to the loopback bridge.
2. The bridge forwards to the host proxy over a Unix socket.
3. The host proxy checks `network.allow` **before** DNS lookup or connecting.
   Blocked requests return 403.
4. Allowed connections are forwarded; HTTPS uses CONNECT and pumps bytes both
   ways. Each decision is audited.

Because DNS happens only inside the proxy after the allowlist check, a blocked
host cannot leak through DNS. Direct DNS and direct TCP have no route.

## Audit log

- Persistent: `${XDG_STATE_HOME:-~/.local/state}/warden/audit.jsonl`,
  append-only, mode `0600`, written by the parent.
- Traces: `.../warden/traces/<timestamp>.jsonl`, consumed by `warden init`.
- Linux strace temp files: `/tmp/warden-strace-*.log`, deleted after import.

Events carry `timestamp`, `type` (`file` or `network`), `action`, `resource`,
`allowed`, and `reason`. Read them with `warden logs`.

## Limits

On Linux, `memory_mb` samples resident memory of the launcher process group every
25 ms; `timeout_s` is a wall-clock timer. On breach Warden sends SIGTERM, waits
750 ms, sends SIGKILL, and logs a `limit` event.

Other backends vary in what they enforce — verify on your platform with
`warden doctor --prove`. No backend throttles CPU or uses cgroups for limits.
See [Platform Support](testing-platforms.md).
