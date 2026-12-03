# Proof and Test Results

Current beta.12 CI results, including the Windows WFP gateway skip, are on the
[platform test results](/testing) page. For prerequisites and audit limits, see
[Install](install.md) and [Security](security.md).

`warden doctor --prove` checks native containment on your machine. The Linux
harness below produces a detailed fixture report.

## What the harness checks

`testdata/proof/run-proof.sh` runs a harmless fixture under `warden run` and
verifies the deny-by-default contract:

| Step | Expected |
|---|---|
| Read a granted file | SUCCESS |
| Write a granted file | SUCCESS |
| Read `~/.ssh/id_rsa` | BLOCKED |
| Read an unlisted file | BLOCKED |
| HTTP to the allowlisted loopback host | SUCCESS |
| HTTP to `blocked-w4rd3n.invalid` | BLOCKED (403) |
| Allowlisted env var | VISIBLE |
| Unlisted env var | BLOCKED |

Every result is void unless the target first proves it started inside the sandbox
via the `WARDEN_SANDBOX_UP` marker. That positive control rules out "everything
was blocked because nothing ran".

## Run it

```bash
go build ./cmd/warden
bash testdata/proof/run-proof.sh ./warden
```

Requires Linux with `bwrap` and `strace`. Artifacts go to
`evidence/<platform>/<stamp>/`:

- `results.jsonl` — expected, observed, and verdict per step;
- `audit.jsonl` — audit records from this run, including the real network denial;
- `summary.json` — machine-readable verdict;
- `evidence.md` — the human-readable table.

The fixture touches only harness temp files and loopback addresses.

## What the tests do not prove

The [Security Review](security.md#known-limitations) documents the audit blind
spots and enforcement gaps. For example, Windows denied file opens produce no
ETW event, and limit enforcement differs outside Linux. The
[compatibility page](compatibility.md) records which real servers pass,
conditionally pass, or fail.

Unit, integration, and escape tests are described in [Testing](testing.md).
