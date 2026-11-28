# Proof & Test Results

See the [platform test results](/testing) for the beta.12 native CI runs,
including the Windows WFP gateway skip, and the historical Linux and Docker
proofs. For current prerequisites and audit limits, see the [installation
guide](install.md) and [security model](security.md).

Use `warden doctor --prove` to exercise native containment on your machine.
The separate Linux harness below produces a detailed fixture report.

## What the proof harness checks

`testdata/proof/run-proof.sh` runs a harmless fixture target under
`warden run` and verifies the deny-by-default contract end to end:

| Step | Expected | Mechanism |
|---|---|---|
| read allowed file | SUCCESS | granted path |
| write allowed file | SUCCESS | granted path |
| read secret file (`~/.ssh/id_rsa`) | BLOCKED | not granted |
| read unlisted file | BLOCKED | not granted |
| HTTP to `127.0.0.1` (allowlisted) | SUCCESS | egress proxy allows |
| HTTP to `blocked-w4rd3n.invalid` | BLOCKED (HTTP 403) | egress proxy denies; audit records `allowed=false` |
| allowlisted env var | VISIBLE | `env.allow` |
| unlisted env var | BLOCKED | filtered before spawn |

Every result is voided unless the target first proves it started inside the
sandbox (the `WARDEN_SANDBOX_UP` marker file)a positive control against
"the sandbox blocked everything because nothing ran".

## Run it yourself

```bash
go build ./cmd/warden
bash testdata/proof/run-proof.sh ./warden
```

Requires Linux with `bwrap` + `strace` (the native backend is the one
exercised). The harness writes its artifacts to `evidence/<platform>/<stamp>/`:

- `results.jsonl`one record per step with expected/observed/verdict
- `audit.jsonl`the Warden audit records from this run only, including the
  real network-denial event for the blocked host
- `summary.json`machine-readable verdict
- `evidence.md`the human-readable table shown at the end

The fixture target only touches harness-created temp files and loopback
addresses; it cannot reach your real files or the internet.

## Known gaps that the tests do not paper over

The platform-specific audit blind spots and enforcement limits are documented
honestly in the [Security Review](security.md#known-limitations)e.g. Windows
denied file opens produce no ETW event by OS design, and macOS/Docker do not
enforce memory or timeout limits. The compatibility matrix
([18 servers](compatibility.md)) documents exactly which real-world MCP
servers pass, conditionally pass, or fail.

## Test suite

Unit, integration, and escape tests: see [Testing](testing.md) and
[`TESTING.md`](https://github.com/Prof-bilal/Warden/blob/main/warden-starter/warden/TESTING.md).
See the [platform test results](/testing) for the linked CI jobs and their scope.
