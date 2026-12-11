# Distribution target audit

Checked 2026-12-10. GitHub repository state was queried from the GitHub API;
`last push` is repository activity metadata, not proof that a proposed Warden
integration works or that maintainers will accept a PR. Detailed content and
contribution-path review is recorded only for the candidates explicitly called
out below and in `distribution/upstream-prs/`.

## Count correction

The source brief's count of 35 combined GitHub and directory targets does not
match its enumeration:

- 20 primary MCP-server/agent repositories
- 12 GitHub lists
- 4 web registries/directories
- 3 bonus GitHub targets

That is 36 primary targets or 39 including the bonus repositories. The list
section itself is titled “Top 15” but names 12 GitHub lists and 4 websites.
Treat the original count and traffic/lift estimates as unverified planning
claims, not as a vetted target set.

## Primary server and agent repositories

| Target | Archived | Last push | Fit and next step |
|---|---:|---:|---|
| [wonderwhy-er/DesktopCommanderMCP](https://github.com/wonderwhy-er/DesktopCommanderMCP) | No | 2026-12-10 | High fit; Linux beta.12 MCP startup and denied-egress smoke evidence is in `distribution/upstream-prs/desktop-commander-evidence.md`. Wait for stable and broaden policy tests before drafting upstream docs. |
| [modelcontextprotocol/servers](https://github.com/modelcontextprotocol/servers) | No | 2026-12-10 | Reference implementations are described as educational, not production-ready. Do not add a product promotion. |
| [microsoft/playwright-mcp](https://github.com/microsoft/playwright-mcp) | No | 2026-12-09 | Active; browser process, socket, and browsing egress behavior remains untested. Defer. |
| [executeautomation/mcp-playwright](https://github.com/executeautomation/mcp-playwright) | No | 2025-12-13 | Last code push is about a year old despite recent metadata updates. Deprioritize; check maintenance and current launcher before any PR. |
| [oraios/serena](https://github.com/oraios/serena) | No | 2026-12-10 | Active; Python launcher, state writes, and egress need a server-specific run and policy. |
| [github/github-mcp-server](https://github.com/github/github-mcp-server) | No | 2026-12-10 | Active; test token forwarding and required hosts. Never imply hostname policy replaces token scopes. |
| [crystaldba/postgres-mcp](https://github.com/crystaldba/postgres-mcp) | No | 2026-11-30 | Active; validate database credential handling, local socket behavior, and data writes. |
| [mongodb-js/mongodb-mcp-server](https://github.com/mongodb-js/mongodb-mcp-server) | No | 2026-12-10 | Active; validate Atlas credential forwarding and endpoint requirements. |
| [firecrawl/firecrawl-mcp-server](https://github.com/firecrawl/firecrawl-mcp-server) | No | 2026-12-10 | The brief's `mendableai` owner redirects to `firecrawl`; validate current repo and outbound crawling requirements. |
| [browserbase/mcp-server-browserbase](https://github.com/browserbase/mcp-server-browserbase) | **Yes** | 2026-07-20 | Archived; drop from PR queue. |
| [containers/kubernetes-mcp-server](https://github.com/containers/kubernetes-mcp-server) | No | 2026-12-10 | Active; high-impact kubeconfig/cluster access requires an exact tested policy before any example. |
| [hashicorp/terraform-mcp-server](https://github.com/hashicorp/terraform-mcp-server) | No | 2026-12-10 | Active; validate Terraform subprocesses, provider downloads, and cloud credentials. |
| [cloudflare/mcp-server-cloudflare](https://github.com/cloudflare/mcp-server-cloudflare) | No | 2026-10-22 | Active but last code push is older than the newest metadata; test current API hosts and token needs. |
| [upstash/context7](https://github.com/upstash/context7) | No | 2026-12-10 | Active; high-discovery fit, but docs retrieval egress and package execution need a tested policy. |
| [ahujasid/mcp-for-blender](https://github.com/ahujasid/mcp-for-blender) | No | 2026-12-08 | Active; validate local Blender IPC and Python execution before recommending confinement. |
| [Softeria/ms-365-mcp-server](https://github.com/Softeria/ms-365-mcp-server) | No | 2026-12-10 | Active; validate Graph auth, token exposure, and required hosts. |
| [modelcontextprotocol/inspector](https://github.com/modelcontextprotocol/inspector) | No | 2026-12-10 | Active developer tool, not a typical target MCP server. Any example must address its own launch path and past RCE threat model. |
| [cline/cline](https://github.com/cline/cline) | No | 2026-12-10 | Active agent host. Consider a general sandboxing guide only after establishing supported extension points; no server-specific claim. |
| [anomalyco/opencode](https://github.com/anomalyco/opencode) | No | 2026-12-10 | Active agent host; check existing native sandbox docs before proposing anything. |
| [google-gemini/gemini-cli](https://github.com/google-gemini/gemini-cli) | No | 2026-12-10 | Active agent host with its own security docs; compare existing controls before proposing an optional wrapper. |

## Bonus agent repositories

| Target | Archived | Last push | Fit and next step |
|---|---:|---:|---|
| [Aider-AI/aider](https://github.com/Aider-AI/aider) | No | 2026-05-22 | No recent code push in this snapshot; deprioritize until maintenance and integration fit are checked. |
| [openai/codex](https://github.com/openai/codex) | No | 2026-12-10 | Active agent host; check its built-in sandboxing and contribution rules before proposing a wrapper. |
| [FlorianBruniaux/claude-code-ultimate-guide](https://github.com/FlorianBruniaux/claude-code-ultimate-guide) | No | 2026-12-10 | Active community guide; check its current comparison methodology and contribution rules before suggesting an entry. |

## GitHub lists

| Target | Archived | Last push | Fit and next step |
|---|---:|---:|---|
| [punkpeye/awesome-mcp-servers](https://github.com/punkpeye/awesome-mcp-servers) | No | 2026-12-09 | Active, but Warden is a CLI/runtime, not an MCP server. Do not submit under a server list. |
| [appcypher/awesome-mcp-servers](https://github.com/appcypher/awesome-mcp-servers) | **Yes** | 2026-05-06 | Archived; drop. |
| [wong2/awesome-mcp-servers](https://github.com/wong2/awesome-mcp-servers) | No | 2026-07-13 | List scope is MCP servers; category fit for a sandbox CLI is unproven. Do not submit without a matching category. |
| [punkpeye/awesome-mcp-clients](https://github.com/punkpeye/awesome-mcp-clients) | No | 2026-06-07 | Warden is not an MCP client; drop unless the taxonomy explicitly accepts security middleware. |
| [AIM-Intelligence/awesome-mcp-security](https://github.com/AIM-Intelligence/awesome-mcp-security) | No | 2025-04-24 | Recent open PRs add security tools; one-line patch prepared and linked in `distribution/upstream-prs/`. |
| [slowmist/MCP-Security-Checklist](https://github.com/slowmist/MCP-Security-Checklist) | No | 2025-04-28 | Checklist/recommendation document, not an obvious product directory. Inspect its checklist scope before suggesting a control. |
| [corca-ai/awesome-llm-security](https://github.com/corca-ai/awesome-llm-security) | No | 2025-08-20 | `Tools` section includes agent security tools and a CLI; contribution guide allows PRs. One-line draft prepared; recheck maintainer activity before opening. |
| [hesreallyhim/awesome-claude-code](https://github.com/hesreallyhim/awesome-claude-code) | No | 2026-12-10 | Active, but GitHub currently restricts PR creation to collaborators and shows zero open PRs. Do not prepare a direct PR; use only a maintainer-approved contribution path. |
| [cooler333/awesome-claude-code](https://github.com/cooler333/awesome-claude-code) | No | 2026-12-09 | Active but small (18 stars in this snapshot); low priority until audience value is demonstrated. |
| [tolkonepiu/best-of-mcp-servers](https://github.com/tolkonepiu/best-of-mcp-servers) | No | 2026-12-10 | Active MCP-server ranking; Warden is not a server, so category mismatch. |
| [agarrharr/awesome-cli-apps](https://github.com/agarrharr/awesome-cli-apps) | **Yes** | 2026-10-12 | Archived; drop. |
| [e2b-dev/awesome-ai-agents](https://github.com/e2b-dev/awesome-ai-agents) | No | 2026-12-05 | Broad category could fit; check whether tools/infrastructure are accepted and follow exact contribution format. |

## Web directories

| Target | Fit and current terms | Decision |
|---|---|---|
| [Official MCP Registry](https://registry.modelcontextprotocol.io/) | Registry is for publishing MCP servers; Warden is a CLI/runtime, not a server. | Do not publish Warden as a server. A companion inspector server would be a separate product and requires its own implementation. |
| [Glama](https://glama.ai/mcp/faq) | Submission docs accept open-source MCP servers and hosted MCP connectors. Warden itself is neither. | No direct product listing. |
| [MCP.so](https://mcp.so/submit) | The current form includes CLI tools. It currently shows a $69 paid listing and site-stated audience metrics; the $39 claim in the source brief is stale. | A category fit exists, but defer payment until an organic submission path and referral measurement are confirmed. |
| [MCP Market](https://mcpmarket.com/submit) | Current form is for MCP servers, remote MCP servers, and agent skills; the $29 fast-lane offer is a paid server listing. | Warden CLI is not an eligible listing type; do not pay for this slot. |

## Submission policy

Only the `awesome-mcp-security` one-line catalog patch is ready for external
maintainer review in this snapshot. Desktop Commander has a recorded Linux
beta integration smoke test, but its upstream documentation patch remains
gated on a stable Warden release and broader least-privilege workflow testing.
Metadata activity for the other repositories is not enough to justify a PR.
