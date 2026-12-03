# Warden Sandbox Design

Why Warden is built the way it is. Mechanics live in
[Architecture](architecture.md); this page covers goals, responsibilities, and
non-goals.

## Goals

1. **Transparent to the MCP client.** Sandboxing must not change stdio behavior.
2. **Deny by default.** No path, host, or environment variable exists without a
   policy grant.
3. **No root required.** Use unprivileged OS primitives where available.
4. **Small trust boundary.** Prefer native kernels over a VM or heavyweight
   container so there is less code between policy and enforcement.
5. **Fail loud and closed.** A blocked access is logged, and a missing backend
   stops the run instead of falling back to an unsandboxed process.

## Responsibilities

| Component | Owns |
|---|---|
| CLI (`warden`) | Argument parsing, policy lookup, command resolution, exit codes |
| Policy engine | YAML parsing, path resolution, validation, backend translation |
| Sandbox backend | Namespace/token setup, mounts, process spawn, teardown |
| Egress proxy | Hostname allowlist check before DNS, HTTP/HTTPS forwarding |
| Audit logger | JSONL events written outside the sandbox |

The policy engine is the only logic shared by every platform, which keeps it
testable without an OS matrix. Backends implement a common `Spawn(policy)`
interface.

## Key choices

- **Native first.** Linux uses bwrap (the primitive behind Flatpak); macOS uses
  Seatbelt; Windows uses AppContainer with WFP and ETW. Docker is a fallback, not
  a replacement.
- **Proxy for network, mounts for files.** Filesystem restriction is enforced by
  the backend. Network restriction uses a single egress proxy so one allowlist
  check covers every protocol that can be proxied.
- **Approvals stay off stdio.** `--approve` prompts on `/dev/tty`; any prompt
  failure denies. An approved filesystem grant is written to the policy and the
  server restarts, because mounts are fixed at spawn.
- **Evidence outside the sandbox.** Audit records are written by the parent, so
  the sandboxed process cannot edit its own log.

## Non-goals

- **Agent identity.** Warden limits what a server can do, not who is acting
  through the client.
- **Multi-tenant hosting.** Warden targets a local developer machine, not a
  shared server. The HTTP gateway is a single-policy boundary per instance.

See [Security](security.md) for the threat model and known gaps.
