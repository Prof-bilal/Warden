# Draft PR: Add Warden to LLM security tools

**Target:** [corca-ai/awesome-llm-security](https://github.com/corca-ai/awesome-llm-security)

**Target revision checked:** `c8ae124c5768aa4ca087ccf978c24fb41789ed61` (2026-12-10)

**Contribution rule checked:** `CONTRIBUTING.md` asks contributors to follow the Awesome Manifesto and submit a PR. The README has a `Tools` section that includes agent security tools and CLIs.

**Patch:** [awesome-llm-security.patch](awesome-llm-security.patch)

## Proposed PR title

`Add Warden to LLM security tools`

## Proposed PR body

Adds Warden to the existing Tools section. Warden is a pre-1.0 CLI for running
local AI agents and MCP servers under explicit OS-native filesystem,
environment, and network policies. The entry describes the tool's scope and
maturity without claiming that it detects all attacks or provides a complete
security guarantee.

Disclosure: I maintain Warden.

## Review evidence

- The README's `Tools` section already includes LLM and agent security
  utilities, including an agent security CLI.
- The contribution guide permits PRs and links the Awesome Manifesto.
- The one-line entry is placed in the existing Tools section; it does not
  change the list structure or claim endorsement.
- Target revision was cloned and inspected on 2026-12-10. The last code push
  recorded in the metadata snapshot was 2025-08-20, so maintainer activity
  should be rechecked before opening.
- Public release snapshot: npm `beta=0.2.0-beta.12`, `latest=0.1.16`, and
  GitHub latest stable `v0.1.17`. The entry says pre-1.0; it does not imply
  stable `v0.2.0` is published.

## Before opening

Refresh the target branch and inspect recent issues/PRs. Confirm that Warden
is not already listed and that maintainers still accept entries in this
section. This packet is prepared locally; no PR has been opened.
