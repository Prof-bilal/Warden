# Contributing to Warden

Warden is still early, and the most useful contributions are:

1. **Platform backend fixes.** Linux uses bwrap, macOS Seatbelt, Windows
   AppContainer with WFP and ETW, and Docker is the fallback. Every backend must
   fail closed when an enforcement primitive is unavailable.
2. **Test fixtures.** Small, safe MCP servers and escape-test scripts that show
   a boundary holding — or not holding.
3. **Policy schema review.** Challenge the schema where a real server has no
   honest grant.

## Development setup

```bash
cd warden-starter/warden
go build ./...
go vet ./...
go test ./... -count=1 -p 1
```

Run tests serially: parallel package tests can exhaust the process limit and
fail for unrelated reasons.

Before changing shared code, confirm it cross-builds:

```bash
GOOS=darwin GOARCH=arm64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

## Pull requests

Keep a PR scoped to one change. Add a regression test for a security fix, and
explain which boundary the test proves. Do not weaken or skip a failing escape
test to make CI pass. See [Testing](testing.md) for the checks maintainers run.
