# Warden Security Review

Warden is deny-by-default: nothing inside the sandbox is reachable unless the
policy grants it. This page lists the threats, the control for each one, and
what remains unprotected.

For the agent-specific boundary, see [Protect an AI coding agent](agent-workspace.md).

## Changes that need policy review

Automatic pack selection uses the exact reviewed version. Review the policy
directly when a change involves:

- a host outside the reviewed profile, or any credential host;
- filesystem writes, or protected secret files;
- env names containing `KEY`, `TOKEN`, `SECRET`, `PASSWORD`, or `CRED`;
- disabling secret-file protection or widening grants for a new release.

Use `warden policy-diff` before accepting an upgraded policy. Warden stops when
the backend cannot enforce the sandbox.

## Threats and controls

| Threat | Control | Remaining gap |
|---|---|---|
| **Sandbox escape** — read, write, or connect outside the grant | bwrap mounts only granted paths; a private network namespace has no default route; non-allowlisted env vars are discarded | `bwrap` is trusted external code; the Docker fallback has a larger attack surface (daemon, image) |
| **Policy confusion / path traversal** | Unknown YAML keys are rejected; relative paths resolve from the policy file; root paths and writes inside the runtime base are rejected | Symlinks inside a granted path are not resolved or blocked |
| **Egress proxy bypass** | No default route; `HTTP(S)_PROXY`/`ALL_PROXY` point at the loopback bridge; DNS runs only after the hostname passes the allowlist | Discovery checks executable availability, not every kernel primitive; failure ends execution, with no host-network retry |
| **Audit log tampering** | The parent process writes the log outside the sandbox (mode `0600`); Linux `strace` output is imported after exit | `strace` temp files under `/tmp` could theoretically be observed before import |
| **Credential exposure** | Strict env allowlist; malformed names rejected; empty allowlist means an empty environment | `HOME` plus a broad `~/.ssh` read grant still leaks keys; trace runs unsandboxed and does not redact earlier logs |
| **Resource exhaustion** | Linux samples the process tree every 25 ms and enforces a wall-clock timeout, then SIGTERM → SIGKILL after 750 ms; breaches are audited | Sampling permits brief overshoot; enforcement varies on other backends; no CPU throttling anywhere |
| **Proxy bridge abuse** | Bridge accepts loopback only, is mounted read-only, and the host proxy applies the same allowlist before DNS | A bridge or proxy bug could forward traffic to a non-allowlisted host |

## Known limitations

| Area | Limitation |
|---|---|
| Network enforcement | Namespace failure ends execution; Docker is a separate backend, never an unsandboxed retry. |
| CPU | No CPU throttling or cgroup limits on any platform. |
| Process-tree visibility | Limits cover the tracked child tree; grandchildren spawned outside it can escape limits. |
| macOS Seatbelt | Deprecated by Apple and may be removed with no native fallback. |
| Docker | Requires a running daemon; the in-container bridge must be a Linux ELF binary (cross-compiled on macOS). |
| Windows AppContainer | WFP and ETW audit require an elevated process and fail closed without it; other ETW controllers can also block the run. |
| Windows audit | A denied file open is blocked by the token before it reaches the filesystem, so it appears as an absent allowed operation, not a blocked record. |
| strace | Workload-dependent overhead. Native Linux needs `strace` for file and network auditing and refuses to launch without it. Docker does not use it. |
| Egress proxy scope | Intercepts HTTP/HTTPS only. Raw TCP and UDP cannot be filtered by the proxy. |

## Practices

1. **Trace only trusted code, in a disposable environment, with fake
   credentials.** Trace is unsandboxed.
2. **Never pair `HOME` in `env.allow` with a broad read grant** such as
   `~/.ssh`.
3. **Review denials after each run** with `warden logs --tail 50`; a blocked
   access can mean a missing grant or unexpected server behavior.
4. **Use absolute executable paths** so a checked-in policy resolves the same
   binary every time.
5. **Minimize write grants.** Prefer read-only mounts except where the server
   must create files.
