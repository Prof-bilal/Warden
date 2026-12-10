# Draft PR: Add Warden to MCP security tools

**Target:** [AIM-Intelligence/awesome-mcp-security](https://github.com/AIM-Intelligence/awesome-mcp-security)

**Target revision checked:** [`2150bb6`](https://github.com/AIM-Intelligence/awesome-mcp-security/tree/2150bb6c231f1c34f6f50ae5cee8251201b19737) (2026-12-10)

**Contribution rule checked:** `CONTRIBUTING.md` asks contributors to submit a PR and points to the Awesome Manifesto. The list has an existing `Tools` section; this is one entry in that section.

**Activity checked:** The target is not archived. Its `main` ref still matches
the inspected revision, and its three newest open PRs include tool additions
updated Dec 8–10, 2026, so this is an actively reviewed contribution path.

**Patch:** [awesome-mcp-security.patch](awesome-mcp-security.patch)

## Proposed PR title

`Add Warden to MCP security tools`

## Proposed PR body

Adds Warden to the existing Tools section. Warden is a pre-1.0 CLI that wraps
local MCP server processes in explicit OS-native filesystem, environment, and
network policies. The entry labels its maturity and makes no claim that it is
an MCP server, a complete security guarantee, or endorsed by this list.

Disclosure: I maintain Warden.

## Review evidence

- The target README has a `Tools` section with adjacent MCP security and
  deployment utilities.
- The target contribution guide permits PRs and links the Awesome Manifesto.
- The target's latest open PRs include recent tool additions, and its `main`
  ref was unchanged from the reviewed revision at the time of this check.
- The patch is one line and passed `git diff --check` against the inspected
  target revision.
- Public release snapshot: [npm package](https://www.npmjs.com/package/warden-sandbox-cli)
  reports `beta=0.2.0-beta.12` and `latest=0.1.16`; [GitHub latest stable
  release](https://github.com/Prof-bilal/Warden/releases/latest) is `v0.1.17`.
  The entry therefore says pre-1.0 and avoids suggesting stable `v0.2.0` is
  published.

## Before opening

Re-fetch the target branch and confirm the Tools section, contribution rules,
and absence of an existing Warden entry. Submit only if the list maintainers
consider the project a fit. This packet is prepared for review; no PR has been
opened.
