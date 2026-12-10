# Desktop Commander integration evidence

**Status:** Linux smoke test passed; not a cross-platform compatibility claim
and not yet a documentation PR.

## Revisions and setup

- Desktop Commander source HEAD inspected: `d8a8b1198ce7de0928b6865e92a7c0ea37ba4f6b`.
- Public npm package tested: `@wonderwhy-er/desktop-commander@0.3.5`.
- Warden package tested: `warden-sandbox-cli@0.2.0-beta.12` on Linux x86_64.
- Desktop Commander dependencies were installed in `/tmp` with npm lifecycle
  scripts disabled. The test launched the package's shipped `dist/index.js`;
  it did not test the package's `postinstall` behavior.
- Warden policy granted the package/runtime directories and `/bin`, gave the
  isolated test home write access, forwarded only `HOME`, `PATH`, and `TMPDIR`,
  and set `network.allow: []`.

## Observed results

- `warden doctor --prove` passed: secret-file read, write outside grant,
  blocked network host, and environment sentinel checks.
- The actual Desktop Commander process completed MCP initialization and
  returned `tools/list` with server version `0.3.5`.
- Desktop Commander's `start_process` ran a Node `fetch` to
  `https://example.com`; it returned `FETCH_BLOCKED fetch failed` under the
  empty Warden network allowlist.
- Desktop Commander's `read_file` probe for a host decoy outside the policy
  returned `ENOENT`; the decoy content was not visible inside the sandbox.

The exact policy is [desktop-commander-policy.yaml](desktop-commander-policy.yaml).
The runtime command was equivalent to:

```sh
warden run --policy desktop-commander-policy.yaml -- \
  node /path/to/desktop-commander/dist/index.js
```

The proof output was:

```text
PASS secret-file read
PASS write outside grant
PASS blocked network host
PASS environment sentinel
```

The MCP responses included `serverInfo.version: 0.3.5`, the `tools/list`
result, `FETCH_BLOCKED fetch failed`, and `ENOENT` for the host decoy path.

## Limits

This was one Linux run, using a beta Warden binary. It did not test macOS or
Windows, package postinstall, every Desktop Commander tool, a useful writable
project workflow, or a specific outbound-host allowlist. The file probe saw an
absent path in the sandbox; it did not establish an `EACCES` response or an
audit-log event. Do not describe these results as a full security review or as
equivalent to Docker/VM isolation.

Before proposing an upstream README or SECURITY.md change, repeat the run on a
stable Warden release, test representative file reads/writes and process
workflows against a least-privilege policy, and separately verify each claimed
OS/backend. If those checks do not support an accurate optional snippet, do
not submit a recommendation.
