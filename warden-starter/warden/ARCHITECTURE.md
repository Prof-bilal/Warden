# Architecture

## Ecosystem gateway and creator evidence (development checkout)

The existing run boundary and YAML schema are unchanged. `connect`/`serve` add
standard stdio/authenticated Streamable HTTP around `internal/mcpbridge`, with
separate version-1 JSON MCP rules. Local upstreams launch only through a
digest-pinned Warden run subprocess; remote HTTP upstreams use independent
session state and credentials and cannot receive process isolation. Gateway
rules deny unnamed tools/resources/prompts, enforce exact string argument
constraints, refresh tool definitions before calls, and optionally pin definition
hashes. Unsupported capability paths fail explicitly.

The advertised protocol is the bounded 2025-11-25 request/response subset.
Initialization may request another version: Warden offers 2025-11-25 and strips
unsupported client capabilities before upstream initialization. The client must
accept that version before sending initialized. HTTP session requests must carry
the negotiated MCP-Protocol-Version header. Negotiation adds no permissions.
2026-07-28/MRTR, tasks, pagination, subscriptions and server-originated sampling,
elicitation and roots remain unsupported. HTTP uses loopback binding, authority
and Origin checks, authenticated owner-bound sessions, bounded size/time/session
limits, cancellation cleanup, and private stop credentials. Existing-issuer
RS256 verification uses a trusted local JWKS and resource audience; no dynamic
OAuth discovery fetch or upstream OAuth exchange is implied. The legacy proxy
retains its custom TCP behavior and documented unsandboxed upstream limitation.

`internal/attestation` hashes artifact trees and signs completed allowed/denied
stdio checks with Ed25519. Evidence also binds policies, MCP rules, manifests,
argv, the Warden binary, platform/backend, protocol, issuer and expiry. Verification
requires independent issuer trust and a fresh trusted local revocation snapshot.
It does not certify complete safety or bind all system interpreter/base-runtime
content. `internal/maintenance` supplies conservative permission diffs and explicit
local aggregate events; gateway journals redact payloads/credentials by construction.
Signing keys, gateway journals and control files are checked against resolved
upstream grants, executable directories and readable runtime paths, including
existing ancestor symlinks. This private-state guard adds no sandbox grants.
Native platform, full protocol, issuer federation, live-host and pilot release
gates are recorded in the repository's batch status, rather than inferred from
unit tests or signature validity.

The npm preview launcher verifies the versioned GitHub release checksum before
installing or executing cached bytes and writes setup progress only to stderr.
Preview packages pin their exact release; stable caches exclude previews. The Go
updater saves the authenticated checksum manifest beside its verified cache so
the npm launcher can validate later offline launches. These HTTPS manifests do
not provide independent publisher signature verification. Native release gates
and scenario coverage are recorded in
`docs/operations/release-preview-status.md`.

## Goals

1. **Transparent to the MCP client.** The AI client (Claude, an IDE, etc.)
   should not know or care that the server is sandboxedstdio in/out
   behaves identically to running the server directly.
2. **Deny by default.** No filesystem path, network host, or env var is
   available unless the policy explicitly grants it.
3. **No root required.** Should work in a normal developer environment
   without sudo, using unprivileged namespaces where the OS supports them.
4. **Small trust boundary.** Prefer OS-native sandboxing primitives over
   a heavyweight VM/container layer, so there's less code between "policy"
   and "enforcement" to audit.
5. **Fail loud, not silent.** A blocked access attempt should be logged and
   optionally surfaced to the user immediately, not swallowed.

## Components

```mermaid
flowchart TB
    Client["MCP Client\n(Claude / IDE / agent)"] -- stdio --> CLI

    subgraph Warden
        CLI["warden CLI\n(entry point, arg parsing)"]
        Policy["Policy Engine\n(parses policy.yaml, validates schema)"]
        Backend["Sandbox Backend\n(OS-specific)"]
        Audit["Audit Logger\n(access attempts, blocks)"]
        Proxy["Egress Proxy\n(DNS + connect allowlist)"]
    end

    CLI --> Policy
    Policy --> Backend
    Backend -- spawns --> Server["MCP Server process\n(sandboxed)"]
    Server -- stdio --> CLI
    Server -- network calls --> Proxy
    Proxy -- allowed only --> Internet[(Allowlisted hosts)]
    Backend --> Audit
    Proxy --> Audit
```

### 1. CLI (`warden`)

Entry point. Subcommands:

- `warden run --policy <file> -- <command...>`run a server under a policy.
- `warden run --policy <file> --approve [--approve-timeout <dur>] -- <command...>` —
  interactive approval mode (M7): the first out-of-policy access prompts on
  the controlling terminal instead of only hard-failing (see below).
- `warden trace -- <command...>`run **unsandboxed** but instrumented,
  logging every file/network access, to help generate a starter policy.
- `warden init [--log <file>] [--output <file>] [-- <command...>]`scaffold
  a non-overwriting policy file from a JSONL trace log.
- `warden logs`view/tail the audit log for a past or running session.

### 2. Policy Engine

Parses and validates the policy YAML (schema below), resolves relative
paths, and translates the declarative policy into the specific arguments
each sandbox backend needs (bind mounts, seccomp filters, network rules).
This is the one piece of logic that's shared across all platformskeeping
it isolated from the backends makes it easier to test without needing a
Linux/macOS matrix in CI.

### 3. Sandbox Backends

One implementation per platform, behind a common interface
(`Spawn(policy) -> (pid, stdio pipes, error)`):

- **Linuxbubblewrap (`bwrap`).** Unprivileged user namespaces, bind-mount
  only the declared paths, drop unneeded capabilities. Mature, used by
  Flatpak in production for years, no root needed.
  - **Runtime base:** `/usr` and `/lib64` are explicitly bound read-only.
    (Critical: on merged-`/usr` systems like Arch, `/lib64` is a symlink
    into `/usr/lib` and bwrap does not follow symlinks across bind mounts,
    so both must be bound explicitly or all dynamically-linked binaries fail.)
  - **Pseudo-fs:** `/dev`, `/proc`, and a fresh `/tmp` (tmpfs) are mounted.
  - **Env passthrough:** Only names in `env.allow` are forwarded from the
    parent environment. Empty allowlist ⇒ empty environment.
- **macOS`sandbox-exec` (Seatbelt profiles).** Apple-provided, deprecated
  but functional and still the most practical unprivileged option; profile
  is generated from the policy. Network is deny-by-default except loopback
  TCP to the egress proxy bridge (and its Unix socket). Structured file-deny
  audit events are Linux/`strace`-only; Seatbelt still enforces file denies
  as EPERM, and the egress proxy records network allow/deny decisions.
- **FallbackDocker.** Used when the native backend for the current OS is
  unavailable, or explicitly requested via `--backend docker`. Preference
  order for `--backend auto` (the default):
  - Linux: `bwrap` → Docker → fail closed
  - macOS: `sandbox-exec` → Docker → fail closed
  - other: Docker → fail closed
  Heavier than native primitives, but works anywhere a Docker daemon is
  usable. Containers run `--network none` with the same loopback proxy-bridge
  pattern as Linux; host paths are bind-mounted deny-by-default. The image
  defaults to `alpine:3.20` (override with `WARDEN_DOCKER_IMAGE`). The
  in-container proxy bridge must be a Linux ELF `warden` binary: on Linux
  hosts the current executable is used; on macOS/Windows set
  `WARDEN_DOCKER_BRIDGE` to a cross-compiled Linux binary (macOS auto-detect
  still prefers Seatbelt when `sandbox-exec` is present).
- **WindowsM5.** An AppContainer backend will use a restricted token,
  filesystem capabilities, Windows Filtering Platform rules, ETW audit
  events, and a Job Object for process-tree limits. Until all of those
  enforcement primitives are installed successfully, Warden refuses to run;
  it never falls back to a plain Windows process.

### 4. Egress Proxy

Filesystem restriction is handled by the sandbox backend directly (bind
mounts), but network restriction uses a small local proxy. The sandbox gets a
fresh network namespace with no external route. A loopback bridge is its only
network listener; it forwards HTTP proxy traffic over a private Unix socket to
the host-side proxy. `HTTP_PROXY`, `HTTPS_PROXY`, and `ALL_PROXY` point to that
bridge. Direct connects and direct DNS have no route; the host-side proxy
checks `network.allow` before it performs any DNS lookup or opens an upstream
connection. It logs every allow/deny decision.

With `--approve`, the proxy consults an approver callback before denying:
the user may allow the host once, for the session (in-memory allowlist), or
persistently (allowlist plus append to the policy file). Prompts go to
`/dev/tty`never the MCP stdio channeland any prompt failure denies
(fail closed). See `docs/approve.md`.

### 5. Audit Logger

Structured (JSON-lines) log of every access attempt: timestamp, type
(file/network), action, resource, allowed/blocked, and reason. On Linux,
Warden runs `strace -f` outside the sandbox to capture file and low-level
network syscalls without granting the target write access to the evidence.
The egress proxy records its hostname decisions separately. `warden logs`
prints the persistent JSONL stream.

Approval decisions are audit events too (`type: approval`), so `warden logs`
shows who-allowed-what alongside the underlying access attempts. On Linux,
`--approve` additionally tails the live strace stream for file denials worth
prompting about; an approved filesystem grant is saved to the policy file
and the CLI respawns the server (bind mounts are fixed at spawn, so a
restart is the only way a wider filesystem grant takes effect).

### 6. Limits and trace mode

`trace` runs a command without sandbox restrictions under external `strace`
instrumentation, so the observed process cannot edit its own trace. `init`
uses only successful observed accesses to produce a conservative starter
policy; it omits runtime paths already provided by the Linux backend.

For a sandboxed Linux run, Warden puts the child in a dedicated cgroup v2
leaf (direct user delegation or `systemd-run --user --scope`) and enforces
`limits.memory_mb` with `MemoryMax` and an 85% `MemoryHigh` watermark. The
same leaf enforces `limits.pids_max` (default 256) and optional
`limits.cpu_quota_pct`; the `/tmp` tmpfs size comes from `limits.tmpfs_mb`
(default 64). Kernel OOM/limit breaches and `limits.timeout_s` are reported
as structured limit errors; wall-clock timeout remains the supervisor timer.
If cgroup v2 is unavailable, Warden logs one debug note and falls back to
the process-group timeout supervisor.

## Policy schema (draft)

Version 2 process policies may include `temporary_grants`. Each entry names one
exact host or read path and an RFC 3339 expiration. The loader drops expired
entries. The Linux and Windows native backends terminate the run at the
earliest expiration of a temporary permission used by it.

Version 2 also supports an optional `guard` section. Pass the policy with
`warden guard ... --policy` to require a longer release cooldown or strict
registry metadata checks.

```yaml
command: ["/usr/bin/node", "server.js"] # required: absolute path, or a bare name on PATH (npx/uvx/node) resolved via LookPath at launch

filesystem:
  read: ["./data"]               # read-only bind mounts
  write: ["./output"]            # read-write bind mounts (subsumes reads underneath; a path in both is coalesced to write)
  deny: ["./.env", "./**/*.pem"] # masks matching paths inside visible grants
  protect_secrets: true            # deterministic filename protection; no content classifier
  # everything else is invisible inside the sandbox, not just unreadable

network:
  allow: ["api.github.com"]      # hostnames the server may connect to
  # DNS resolution for non-allowlisted hosts fails; no leakage via DNS

env:
  allow: ["GITHUB_TOKEN"]        # only these vars are passed through
  # (values come from the parent environment, not stored in the policy file)
  deny: ["*_TOKEN", "*_SECRET", "*_KEY"] # deny wins over allow

limits:
  memory_mb: 512          # cgroup v2 MemoryMax; MemoryHigh is 85%
  timeout_s: 300          # wall-clock timeout
  pids_max: 256           # default when omitted; 0 also uses the default
  cpu_quota_pct: 0        # optional CPUQuota percentage; 0 disables
  tmpfs_mb: 64            # /tmp tmpfs size; 0 uses the 64 MB default
  # process is killed if a limit is exceeded
```

Open question for M2/M3: should the policy support a "learn mode" flag that
runs `trace` automatically on first launch and asks the user to approve a
generated policy interactively? Leaning yesit's a much lower-friction
onboarding path than asking people to hand-write YAML on day one.

## Agent projection extension (development checkout)

`warden agent --policy policy.yaml -- <command>` prepares a sanitized copy before
launching the command through the host-native sandbox (bubblewrap, Seatbelt, or
AppContainer/WFP). The new optional `agent`
section contains `workspace`, `redaction.files` (path, format, exact fields),
`redaction.env`, `redaction.apply: review`, and `secret_exec.profiles` (fixed HTTPS
URL and host environment credential name). Structured field selectors use JSON
Pointer object/table paths; dotenv selectors use variable names. No scanning
is performed. A single project grant is required; originals are never mounted.
Ordinary `warden run` rejects an agent policy to prevent bypassing preparation.
The supervisor alone owns original values, validates immutable placeholders,
reviews sanitized changes with the human, and restores values during apply.
Secret profiles are pre-approved fixed HTTPS GET operations; arbitrary edited
commands never receive real credentials. Full behavior, parser restrictions,
merge atomicity and platform limits are in [agent workspace](docs/agent-workspace.md).

## Non-goals (for now)

- **Agent identity / audit-trail-of-who-asked.** Related but separate
  problem (see the MCP ecosystem's "agent identity" gap)Warden sandboxes
  *what a server can do*, not *who's acting through the client*. Worth a
  follow-on project, not this one.
- **Multi-tenant / server-side deployment.** Warden targets a developer
  running MCP servers locally, not a hosted gateway serving many users.
