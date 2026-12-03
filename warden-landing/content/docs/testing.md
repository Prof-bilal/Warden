# Testing Warden

Warden is a security tool, so the suite has to prove two things: normal MCP
servers still work, and the sandbox boundaries hold when a server misbehaves.

## Local checks

Run from `warden-starter/warden`:

```bash
go build ./...
go vet ./...
go test ./... -count=1 -p 1
go test ./internal/sandbox/... -count=1
```

Run the suite serially (`-p 1`). Parallel package tests can exhaust the process
limit and fail for reasons unrelated to the change.

## What the suite covers

- **Policy logic** (`internal/policy`): valid and invalid YAML, required fields,
  relative path resolution, host syntax, and env allowlists. These tests are
  pure and deterministic, with no OS dependencies.
- **Backend integration**: each backend against its real primitive —
  `bwrap`/`strace` on Linux, `sandbox-exec` on macOS, AppContainer on Windows,
  and Docker when the daemon and image are present.
- **Graceful skips**: a missing primitive skips its tests with a reason instead
  of failing a developer machine or a CI job that cannot support it.

## Escape tests

These are core tests, not extras. Each one should attempt a boundary breach
with a small fixture and assert that it is blocked:

- read a file outside the filesystem grant
- write outside the write grant
- connect to a host that is not allowlisted
- resolve or query a blocked DNS name
- exceed a configured memory or timeout limit

Test the allowed path as well as the denied one. A test that only proves a
command starts does not prove containment, and a Linux network test must
distinguish the allowlisted proxy request from a direct TCP or DNS attempt.

## Windows CI caveat

Hosted GitHub Windows runners cannot open a WFP engine session
(`FwpmEngineOpen0` returns `ERROR_NOT_SUPPORTED`). Warden's capability probe
fails closed and skips WFP-dependent tests with a clear reason.

A green Windows CI job therefore proves compilation and the non-WFP unit tests,
not WFP egress enforcement. Verify WFP on a self-hosted Windows runner:

```bash
go test -v ./internal/sandbox/windows/...
```

The current platform results are on the [Test Proof](/testing) page.

## Fixtures and proof harness

`testdata/` holds sample policies, dummy MCP servers that attempt safe and
unsafe filesystem operations, and scripts that exercise allowed and blocked
network access. Keep fixtures small and deterministic.

The end-to-end Linux proof harness lives at `testdata/proof/run-proof.sh`. Each
run writes `summary.json`, `results.jsonl`, and `audit.jsonl`, which back the
numbers shown on [Test Proof](/testing).

## CI expectations

A change should pass:

- `go build ./...`
- `go vet ./...`
- `go test ./... -count=1 -p 1`
- backend checks where the platform primitive exists; skip with a reason where it does not

Escape tests should run on a host or privileged container that can actually
enforce the boundary. Do not treat a skipped escape test as a pass.

## Coverage

Prioritize the pure policy logic and the escape scenarios over a line-coverage
target for `internal/sandbox`. The highest-value tests are the ones that show a
boundary holding, plus the failure paths: backend unavailable, proxy denial,
policy error, and approval timeout.

## Next steps

- [Test Proof](/testing) — current CI runs and the Linux harness.
- [Platform Support](testing-platforms.md) — per-backend enforcement and limits.
- [Contributing](contributing.md) — build and review workflow.
