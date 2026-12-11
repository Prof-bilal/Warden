# Warden distribution and upstream PR queue

Status: internal draft, checked 2026-12-10. Recheck each target's current
contribution rules immediately before submitting. Review packets and the one
tested integration are recorded in `distribution/upstream-prs/`; queue order is
based on fit, not promised install volume.

The full target metadata audit is in
[`distribution-target-audit.md`](distribution-target-audit.md). The source
brief's “35 total” count is incorrect: it enumerates 35 GitHub repositories
plus 4 web directories (39), and its “Top 15” directory section names 16.
Launch claims and permitted wording are tracked in
[`distribution-claim-ledger.md`](distribution-claim-ledger.md).

## Release facts to include in every submission

- Project: [Prof-bilal/Warden](https://github.com/Prof-bilal/Warden), MIT.
- Public snapshot checked 2026-12-10: npm `latest=0.1.16`, npm
  `beta=0.2.0-beta.12`, and GitHub latest stable release `v0.1.17`.
- The source checkout's candidate is `v0.2.0-beta.12`; it is not stable, and
  neither npm `latest` nor GitHub latest stable points to it. Do not describe
  it as stable or imply that `v0.2.0` has shipped.
- Local containment proof: `npx -y -p warden-sandbox-cli@beta warden doctor --prove`.
- The npm package exposes the executable as `warden` and downloads the
  matching GitHub release binary, checking it against `SHA256SUMS`.
- State platform differences and known limitations. A passing proof only
  demonstrates the checks on the machine where it ran.

## Release gate before external package PRs

Do not open package-manager PRs against the beta fixtures. First publish the
stable `v0.2.0` release through the repository release workflow, then verify
the GitHub release assets and checksums, npm `latest`, and the installed
package's `warden --version` on each supported OS. Run `warden doctor --prove`
on the target OS and capture its plain-text output verbatim. The current command
does not emit JSONL. If any release artifact or
public tag disagrees, stop and correct the release before preparing manifests.

Before describing any feature in an upstream README PR, run the exact target
server through Warden on a disposable environment and record the server
revision, OS/backend, policy, expected workflow, and proof output. An existing
Warden pack classification is not evidence that a current upstream revision
works with a proposed policy.

## Target triage

The source brief's broad target list contains stale or mismatched entries. Do
not raise PRs against these:

| Repository | Current finding | Decision |
|---|---|---|
| [appcypher/awesome-mcp-servers](https://github.com/appcypher/awesome-mcp-servers) | GitHub marks it archived/read-only since Aug 1, 2026. | Drop; no PR possible. |
| [agarrharr/awesome-cli-apps](https://github.com/agarrharr/awesome-cli-apps) | GitHub marks it archived/read-only since Oct 12, 2026. | Drop; no PR possible. |
| [browserbase/mcp-server-browserbase](https://github.com/browserbase/mcp-server-browserbase) | GitHub marks the repository archived; last push was Jul 20, 2026. | Drop; no PR possible. |
| [punkpeye/awesome-mcp-servers](https://github.com/punkpeye/awesome-mcp-servers) | Its stated scope is MCP servers; Warden is a CLI sandbox, not a server. | Drop as category mismatch. |
| [modelcontextprotocol/servers](https://github.com/modelcontextprotocol/servers) | README says its reference implementations are educational, not production-ready products. | No Warden promotion. Offer an educational example only if maintainers request it. |
| [hesreallyhim/awesome-claude-code](https://github.com/hesreallyhim/awesome-claude-code) | GitHub currently restricts PR creation to collaborators and shows zero open PRs. | Do not prepare a direct PR; use only a contribution channel permitted by maintainers. |

Other active repositories in the original list are not automatically good PR
targets. See the full audit for category mismatches, stale code activity,
redirected owners, and the four directory submission terms.

## Candidate upstreams requiring a tested patch

| Priority | Repository | Contribution idea | Gate before raising |
|---|---|---|---|
| 1 | [AIM-Intelligence/awesome-mcp-security](https://github.com/AIM-Intelligence/awesome-mcp-security) | One-line Warden entry in its existing Tools section. | The target was active and reviewing tool-addition PRs on 2026-12-10; a one-line patch is ready. Recheck HEAD and rules immediately before opening, and disclose Warden affiliation. |
| 2 | [wonderwhy-er/DesktopCommanderMCP](https://github.com/wonderwhy-er/DesktopCommanderMCP) | Optional host-native run instructions near its existing security/Docker options. | Linux stdio startup and network-denial smoke evidence is recorded, but the test used beta.12 and did not cover all tools; wait for stable Warden and test a useful least-privilege workflow before suggesting README instructions. |
| 3 | [oraios/serena](https://github.com/oraios/serena) | Optional local stdio sandboxing note in setup documentation. | Verify current launcher, dependencies, writable state and egress; follow the project's CLA/contribution process. |
| 4 | [microsoft/playwright-mcp](https://github.com/microsoft/playwright-mcp) | Explanatory note about OS process boundaries, only if maintainers want it. | README says Playwright MCP is not a security boundary and documents Docker. Warden is not verified for browser runtime, sockets, or arbitrary browsing egress. |
| 5 | [github/github-mcp-server](https://github.com/github/github-mcp-server) | Optional local-process hardening example. | Verify token forwarding, transport, binary runtime, API egress and read-only scope. Warden's catalog entry is candidate, not a reviewed pack. |
| 6 | [punkpeye/awesome-mcp-clients](https://github.com/punkpeye/awesome-mcp-clients) | Consider Warden only if the current list taxonomy includes security middleware/CLI tools. | Inspect taxonomy and contribution criteria; do not assume a CLI sandbox is an MCP client. |
| 7 | [corca-ai/awesome-llm-security](https://github.com/corca-ai/awesome-llm-security) | One-line entry in the existing Tools section. | Category fit and contribution guide checked; code activity is old, so verify current maintainer activity on submission day. Draft packet and patch are prepared. |

Do not send the same promotional snippet to all targets. Each PR should explain
the optional use case in the target project's terminology, contain only the
small documentation change requested, and link to evidence rather than launch
marketing.

### Submission order after the gates above

1. Submit the one-line curated-list PR to
   `AIM-Intelligence/awesome-mcp-security` after rechecking the target branch;
   the exact patch and PR text are in `distribution/upstream-prs/`.
2. Consider the prepared one-line `corca-ai/awesome-llm-security` entry only
   after rechecking maintainer activity and current list rules. Its last code
   push in the audit snapshot was 2025-08-20, so skip it if maintainers are not
   actively reviewing contributions.
3. Submit one optional, narrowly scoped documentation PR to
   `wonderwhy-er/DesktopCommanderMCP` only after an actual server run passes;
   first repeat the smoke test on a stable Warden release and test a useful
   file/process workflow; disclose that this is process containment, not
   equivalent to its Docker isolation option.
4. Prepare a Serena documentation patch only after testing its current Python
   launcher, state writes, and egress. Complete any required CLA step before
   opening it.
5. Ask Microsoft maintainers whether a Warden note belongs in Playwright MCP
   docs. Do not submit a security recommendation until browser process
   behavior, browser networking, and the documented Docker alternative have
   been compared in a reproducible test.
6. Submit a GitHub MCP server example only after verifying the current
   transport and least-privilege token flow. Never suggest that hostname
   allowlisting scopes a GitHub token's permissions.
7. Treat other curated-list PRs as separate, one-line catalog submissions, each
   checked against its live categories and contribution policy on submission
   day. Skip any list where Warden does not fit the taxonomy.

## Draft snippet for review

````markdown
### Optional: run locally with Warden

For local stdio deployments, [Warden](https://github.com/Prof-bilal/Warden)
can run this process under an explicit filesystem, environment, and network
policy. Start with the [reviewed Filesystem example](https://warden.blog/docs/zero-config)
when applicable. See the [installation guide](https://warden.blog/docs/install)
and verify native containment on your machine with:

```sh
npx -y -p warden-sandbox-cli@beta warden doctor --prove
```

Backend coverage and limitations vary by operating system; review the
[security model](https://warden.blog/docs/security) before use.
````

This is a starting draft, not copy to paste unchanged. Rephrase it to match the
repository's existing docs and don't imply that the upstream endorses Warden.
The catalog in this checkout marks Filesystem, Git, and Memory as reviewed;
other profiles are candidates and must not be presented as tested presets.

## 30–60 day execution and measurement

The stated 4.6K baseline and 10K target are planning inputs, not independently
verified install counts. Record a dated baseline before launch. npm download
counts include repeat downloads and are not unique users; npx cache hits,
Homebrew installs, Scoop installs, and WinGet installs have different
measurement coverage. Report each channel separately and label estimates.

| Window | Work | Exit evidence |
|---|---|---|
| Days 1–3 | Close the stable release gate; reconcile GitHub tag, npm tags, website commands, and checksums. Keep beta as the default until stable is public. | One stable version is confirmed across GitHub and npm; install and `doctor --prove` evidence exists for supported platforms. |
| Days 3–7 | Publish a Warden-owned Homebrew tap and Scoop bucket from the stable assets. Prepare WinGet manifests only after Windows installer behavior is confirmed. | Fresh install and upgrade work on clean macOS/Windows machines; package metadata and checksums match release assets. |
| Days 8–14 | Submit only taxonomy-fit curated-list PRs; request listing review from registries where Warden's CLI category is supported. | Each submission has a valid contribution path, exact diff, and recorded maintainer response. |
| Days 15–30 | Run targeted integration tests for the highest-fit local stdio servers, then submit a small number of tailored README/documentation PRs. Publish a technical launch post only with current proof artifacts. | Each README claim is tied to a server revision, policy, OS/backend, and reproducible run; no mass link-only PRs. |
| Days 31–60 | Follow up on reviews, fix documentation friction found by users, and expand to the next server only when the prior integration is documented. Compare channel counts with the dated baseline. | Report net channel deltas, merged links, adoption signals, and remaining gap to 10K; revise the plan from observed results. |

Do not assign a download lift to an unmerged PR or a launch post in advance.
Use the 10K number as a goal, not a forecast. If channel data cannot distinguish
unique installs, say so instead of summing unlike measurements into a unique
user count.

## Package-manager submissions

- Drafts live in `distribution/homebrew/warden.rb` and
  `distribution/scoop/warden.json`. Both currently target beta.12 using hashes
  read from that release's published `SHA256SUMS`; they are validation
  fixtures, not ready-to-submit stable manifests.
- Homebrew tap first: before publishing, replace the beta version/URLs/hashes
  with stable release values and run formula install, upgrade, audit, and
  livecheck. Homebrew Core is a later separate submission, subject to current
  acceptance policy and project eligibility.
- Scoop: before submitting, update the version and URL/hash from the stable
  release, then test install and update on Windows.
- WinGet: submit one package version per PR, containing only the required
  multi-file manifest set. Validate and test the installer on Windows before
  submission. `distribution/winget/README.md` records the verified beta asset
  and stable submission gates; no manifest set is created until installer
  support and Windows behavior are confirmed.
- Keep platform-specific prerequisites visible. WFP egress filtering may
  require an elevated Windows shell; never present a skipped check as proof.

## Evidence and tracking per PR

Record target URL, checked date, contribution guide, exact diff, tested Warden
version, OS/backend, proof output, maintainer response, merge status, and
referral installs where available. Withdraw or correct a submission if its
instructions stop matching the upstream release.
