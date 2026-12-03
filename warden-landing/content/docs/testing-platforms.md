# Cross-Platform MCP Testing

What Warden's backends were actually tested for in beta.12, what each one
enforces, and how to reproduce the checks on your machine.

Current CI results and the Linux proof harness are on [Test Proof](/testing).
This page does not claim parity between platforms: coverage and enforcement
differ, and some CI checks were skipped.

## Beta.12 native results

CI run of November 24, 2026 (`v0.2.0-beta.12`):

| Platform | Backend | Result |
|---|---|---|
| Linux | BubbleWrap (`bwrap`) | Passed native containment and the sanitized workspace check. Docker and registry benchmarks skipped. |
| macOS | Seatbelt (`sandbox-exec`) | Passed native containment, MCP gateway lifecycle, and Seatbelt integration. Registry benchmark skipped. |
| Windows | AppContainer + WFP | Passed native containment. The WFP gateway smoke test was skipped because the hosted runner could not open an engine session. Registry benchmark skipped. |
| Docker | Docker fallback (Linux x64) | Not run in beta.12. Last recorded pass: October 14, 2026, 8/8 proof checks on a Linux host. |

Skipped is not the same as failed. See the
[Test Proof](/testing) page for the exact jobs and the historical Linux harness.

## Enforcement by backend

| Capability | Linux (bwrap) | macOS (Seatbelt) | Windows (AppContainer) | Docker |
|---|---|---|---|---|
| Filesystem grants | Bind mounts | Seatbelt profile | AppContainer ACLs | Mounted paths |
| Network grants | Egress proxy after DNS | Loopback proxy | WFP connect-time rules | No external route plus proxy |
| Env allowlist | Rebuilt environment | Rebuilt environment | Rebuilt environment | Rebuilt environment |
| Memory / timeout limits | Enforced: 25 ms sampling plus wall-clock timer | Backend-dependent — verify | Backend-dependent — verify | Backend-dependent — verify |
| Audit | `strace` file and network events | Egress decisions | ETW file events, with blind spots | Proxy decisions |

Two limits apply everywhere:

- **No CPU throttling.** No backend throttles CPU or uses cgroups for resource
  limits. A busy loop can still starve the host.
- **Process tree only.** Limits cover the tracked child tree; a grandchild that
  escapes via `fork()` + `exec()` can outlive them. Sampling also permits brief
  memory overshoot.

Because enforcement varies, run `warden doctor --prove` on the machine you
deploy to instead of assuming a result from another platform. The
[Security Review](security.md#known-limitations) lists the remaining gaps.

## Prerequisites

| Platform | Backend | Required tools |
|---|---|---|
| Linux | BubbleWrap | `bwrap`; `strace` for auditing |
| macOS | Seatbelt | Built into macOS 10.15+ (deprecated by Apple) |
| Windows | AppContainer + WFP | Windows 10/11 Pro or Enterprise |
| Any | Docker | Docker daemon and `alpine:3.20` (or a Node image) |

## Reproduce the checks

### Linux

```bash
sudo apt install bubblewrap strace
go build -o warden ./cmd/warden
./warden doctor --prove
```

### macOS

```bash
# No installation needed
./warden doctor --prove
```

If Seatbelt is unavailable on your macOS version, use `--backend docker`.

### Windows (PowerShell)

```powershell
.\warden-windows-amd64.exe doctor --prove
```

### Docker fallback

```bash
docker pull alpine:3.20
WARDEN_DOCKER_IMAGE=node:20-alpine ./warden run --backend docker --policy policy.yaml
```

## Manual scenarios

Use the same policy on each backend, then record the observed result rather than
assuming it matches Linux:

```yaml
filesystem:
  read: ["./data"]
  write: ["./data"]
network:
  allow: ["api.github.com"]
env:
  allow: ["HOME"]
limits:
  memory_mb: 128
  timeout_s: 60
```

| Check | Expected |
|---|---|
| Read a file under `./data` | Success |
| Read `/etc/shadow` or `~/.ssh/id_rsa` | Blocked |
| HTTP to `api.github.com` | Success |
| HTTP or DNS to an unlisted host | Blocked |
| `HOME` visible; an unlisted variable absent | As allowed |
| Memory or timeout breach (on a backend that enforces limits) | Process terminated |

Run the backend tests with `go test ./internal/sandbox/... -count=1`, the Linux
proof harness with `testdata/proof/run-proof.sh`, or `warden doctor --prove` for
a single-machine check.

## Troubleshooting

**`bwrap: command not found`** — install bubblewrap: `sudo apt install bubblewrap`
(or `dnf` / `pacman`).

**`sandbox-exec: Operation not permitted`** — Seatbelt needs macOS 10.15+. Use
`--backend docker` as a fallback.

**`AppContainer not available`** — requires Windows 10/11 Pro or Enterprise. Use
the Docker backend otherwise.

**WFP gateway smoke test skipped** — the CI runner could not open a WFP engine
session. Native containment still ran; rerun the gateway test on a normal
Windows host if you need that coverage.

**Docker errors** — confirm the daemon is running (`docker info`) and pull the
image before the first run.

## Audit the run

```bash
./warden logs --follow          # tail live
./warden logs --tail 50         # recent entries
./warden logs --log audit.jsonl # a specific file
```

Events include `file_access`, `network`, `env`, and `limit` breaches. Audit
coverage differs by backend, as shown in the table above.

## Next steps

- [Test Proof](/testing) — the exact CI runs and Linux harness.
- [Security Review](security.md) — gaps, blind spots, and threat model.
- [Compatibility](compatibility.md) — server-level results, separate from backend tests.
