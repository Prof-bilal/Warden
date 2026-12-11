# Distribution brief claim ledger

Checked 2026-12-10. This ledger separates claims suitable for public launch copy
from planning assumptions and claims that need narrower wording.

## Public facts and safe wording

| Claim | Evidence | Safe wording / limit |
|---|---|---|
| The current npm beta is `0.2.0-beta.12`; `latest` is `0.1.16`. | npm registry dist-tags queried 2026-12-10; see [`distribution-pr-queue.md`](distribution-pr-queue.md). | Say beta is available and stable promotion is pending. Do not call `0.2.0` stable or instruct a stable install until the tag exists. |
| Valyu counted 2,675 AI/MCP vulnerability records from Jan 1 through Oct 23, 2026; 1,075 were MCP-related (40%). Monthly disclosures rose from 50 in January to 463 in September. | [Valyu dataset and methodology](https://www.valyu.ai/blogs/mcp-ai-agent-vulnerabilities). | Attribute the counts and cutoff to Valyu. The data includes CVEs and GitHub advisories across MCP, coding agents, and AI infrastructure. It is not a count of attacks or exploited vulnerabilities. Valyu reports no documented exploitation among its MCP entries at the cutoff. |
| MCP tool descriptions can carry prompt-injection instructions. | Invariant Labs demonstration summarized in [OWASP MCP Security Testing Guide](https://owasp.org/www-project-mcp-security/). | Say researchers demonstrated attacks that can induce data access/exfiltration in tested setups. Do not imply every MCP server is exploitable or that this was a confirmed production breach. |
| `mcp-remote` CVE-2025-6514 allowed command execution via a malicious authorization endpoint. | [NVD CVE-2025-6514](https://nvd.nist.gov/vuln/detail/CVE-2025-6514); [JFrog technical analysis](https://jfrog.com/blog/2025-6514-critical-mcp-remote-rce-vulnerability/). | Name the affected version range and patched release if giving remediation details. Omit the 437,000-download figure unless a primary registry snapshot is attached. |
| MCP Inspector CVE-2025-49596 enabled unauthenticated RCE through its client/proxy boundary. | [CVE record](https://www.cve.org/CVERecord?id=CVE-2025-49596). | State affected versions and fix as recorded by the advisory; avoid implying the vulnerability remains unpatched in current releases. |
| Cursor CVE-2025-54135 concerned unauthorized creation of `.cursor/mcp.json` leading to execution. | [NVD CVE-2025-54135](https://nvd.nist.gov/vuln/detail/CVE-2025-54135). | Omit CVSS in launch copy: public sources show conflicting scores (NVD 9.8 vs vendor 8.5). Describe the issue and fixed version only after checking the live vendor advisory. |
| Socket Firewall does not see packages served from a client-side npm cache or warm Maven cache. | [Socket Firewall event documentation](https://docs.socket.dev/docs/sfw-data). | Make the limitation deployment-specific: cached artifacts may avoid a network request and therefore avoid firewall inspection/logging. Do not describe all Socket modes as universally bypassable. |
| Anthropic sandbox-runtime uses deny-then-allow reads, with reads allowed by default. | [Anthropic sandbox-runtime README](https://github.com/anthropics/sandbox-runtime/blob/main/README.md). | Fairly say users must configure `denyRead` to restrict reads; empty `denyRead` means full read access. Avoid implying srt has no other protections or policy mechanisms. |
| Homebrew core acceptance has a project-activity threshold. | [Homebrew Package Acceptance Policy](https://docs.brew.sh/Package-Acceptance-Policy). | Current policy says 75 stars or 30 forks or 30 watchers on the canonical upstream, plus other requirements. Recheck before submission; don’t describe this as the only acceptance criterion. |
| MCP.so currently accepts CLI tools in its submission categories. | [MCP.so submission form](https://mcp.so/submit), checked 2026-12-10. | Current page showed a $69 one-time listing; no free submission path was visible. Price and acceptance must be rechecked before payment. |
| Official MCP Registry and Glama are server/connector directories. | [Official registry](https://registry.modelcontextprotocol.io/) and [Glama FAQ](https://glama.ai/mcp/faq). | Warden is a CLI/runtime, not an MCP server. Do not promise direct listing eligibility unless the directory confirms a suitable category or a real companion server is shipped. |
| MCP Market’s current submission form is for MCP servers, remote servers, and Agent Skills. | [MCP Market submission form](https://mcpmarket.com/submit), checked 2026-12-10. | Warden CLI does not currently match those categories; do not pay for a server listing for the CLI. |

## Planning inputs, not verified outcomes

- The stated 4.6K starting point and 10K+ target are owner-provided planning
  numbers. No source analytics or npm download window was supplied to validate
  the baseline.
- The weekly install curve and per-channel lift ranges are hypotheses, not a
  forecast. Replace them with dated npm download data, Homebrew install data,
  website referral data, and conversion measurements before using them as
  public commitments.
- “35 targets” is an inconsistent count in the source brief. The enumerated
  core set is 20 primary repos + 12 GitHub lists + 4 web directories = 36;
  adding 3 bonus repos yields 39. See [`distribution-target-audit.md`](distribution-target-audit.md).

## Claims requiring product evidence before PR use

- Avoid “only open-source CLI” and “uncontested wedge”; these are broad,
  time-sensitive market claims that a finite competitor table cannot prove.
- Avoid blanket “deny-by-default reads, writes, env vars, and egress across
  Linux/macOS/Windows” until each OS/backend has current end-to-end proof for
  the exact release. Use the [security model](security/agent-threat-model.md)
  and the current proof output instead.
- `warden doctor --prove` currently prints human-readable PASS lines; it does
  not produce JSONL. JSONL audit output is a separate behavior and must not be
  conflated with proof output.
- The Desktop Commander result is one Linux beta smoke run: MCP initialize and
  tool listing succeeded, an out-of-policy secret path was not visible, and a
  denied fetch failed. It is not a cross-platform compatibility claim or a
  tested upstream README snippet. See
  [`../distribution/upstream-prs/desktop-commander-evidence.md`](../distribution/upstream-prs/desktop-commander-evidence.md).
- Do not say the stable release is ready until release artifact hashes,
  platform install/upgrade, and `doctor --prove` have been checked against the
  exact stable tag. Do not use beta Homebrew/Scoop hashes in public manifests.

## Copy rule

Use concrete, attributable incident descriptions and versioned product proof.
Separate demonstrated attack classes, disclosed vulnerabilities, and
confirmed exploitation. Recheck all package versions, prices, repository
status, and policy pages on the day a public PR or launch post is opened.
