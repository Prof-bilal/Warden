export type DocsQuickStart = {
  summary: string;
  steps: string[];
  command?: string;
  caveat?: string;
  next?: { href: string; label: string };
};

/**
 * One-minute orientation for each docs page. Kept short on purpose: the page
 * body below carries the exact flags, limits and evidence.
 */
export const docsQuickStart: Record<string, DocsQuickStart> = {
  index: {
    summary:
      "Warden runs a local tool inside an OS sandbox, so it can only see the files, hosts and environment variables you grant.",
    steps: [
      "Write a policy with only the permissions the program needs.",
      "Run the program with warden run --policy policy.yaml.",
      "Review allowed and denied accesses with warden logs.",
    ],
    command: "warden run --policy ./policy.yaml -- node ./server.js",
    next: { href: "/docs/quickstart", label: "Walk through the first policy" },
  },
  install: {
    summary:
      "Install the warden CLI, then confirm the machine has a working sandbox backend before you run anything.",
    steps: [
      "Install from npm, a GitHub release, or build from source.",
      "Run warden doctor and fix the dependency it names, if any.",
      "Continue to a quickstart once it reports READY.",
    ],
    command: "npm install -g warden-sandbox-cli@beta\nwarden doctor",
    caveat:
      "The first command downloads the platform binary. Linux also needs bwrap and strace.",
    next: { href: "/docs/quickstart", label: "Start a sandboxed run" },
  },
  autopilot: {
    summary:
      "Autopilot builds a read-only Linux sandbox from an approved program and project directory, without writing YAML.",
    steps: [
      "Run warden autopilot setup and resolve anything it reports.",
      "Plan from the project root, then approve the exact program.",
      "Run the task, review the result, and revoke access when done.",
    ],
    command:
      "warden autopilot setup\nwarden autopilot plan\nwarden autopilot approve -- /usr/bin/cat\nwarden autopilot run -- README.md",
    caveat:
      "Linux preview for offline tasks. Editing uses --edit and applies only after you accept the diff.",
    next: { href: "/docs/agent-workspace", label: "Protect a coding agent" },
  },
  quickstart: {
    summary:
      "Write a five-field policy for /bin/cat, run it under Warden, and confirm a file outside the grant is invisible.",
    steps: [
      "Create one allowed folder and one file outside it.",
      "Describe the command, the read path, and empty network/env grants.",
      "Run it, then check warden logs for the allowed and denied decisions.",
    ],
    command: "warden run --policy ./policy.yaml\nwarden logs --tail 5",
    next: { href: "/docs/write-policy", label: "Write your own policy" },
  },
  migration: {
    summary:
      "Preview how v1 policies, digests and MCP launchers change before Warden 2.0 rewrites anything.",
    steps: [
      "Run warden migrate from the project root for a preview.",
      "Read findings for changed digests, empty tool lists and legacy proxies.",
      "Add --write only after the effective policy is confirmed unchanged.",
    ],
    command: "warden migrate ./warden.yaml",
    caveat:
      "Exit 0 means clean, 3 means pending changes or manual findings, 2 is a usage or write error.",
    next: { href: "/docs/schema", label: "Check policy fields" },
  },
  "write-policy": {
    summary:
      "Build a policy from five fields: command, filesystem, network, environment and resource limits.",
    steps: [
      "Start from the command you already use, with an absolute executable path.",
      "Grant the smallest folders, hosts and variable names it needs.",
      "Validate, run, then add only the grants the audit shows are missing.",
    ],
    command: "warden run --dry-run --policy ./policy.yaml",
    caveat:
      "Relative paths resolve from the policy file's folder. A symlink inside a granted path can still point elsewhere.",
    next: { href: "/docs/examples", label: "Copy an example policy" },
  },
  examples: {
    summary:
      "Copy a tested policy for a common MCP server, then adjust the command path and grants for your machine.",
    steps: [
      "Pick the server pattern closest to yours.",
      "Replace command paths and token names; keep grants minimal.",
      "Preview with --dry-run before the first real launch.",
    ],
    command: "warden run --dry-run --policy ./policy.yaml",
    caveat:
      "Examples are starting points, not certification for your installed version.",
    next: { href: "/docs/compatibility", label: "Check server support" },
  },
  "agent-workspace": {
    summary:
      "Let a coding agent edit a sanitized copy of your project while declared files and secrets stay hidden.",
    steps: [
      "Write a policy that marks protected files and environment names.",
      "Launch the agent through warden agent so it edits the copy.",
      "Review the proposed diff and apply only what you accept.",
    ],
    command: "warden agent --policy /path/to/policy.yaml -- claude",
    caveat:
      "Only values you declare are protected. Use fake credentials while testing.",
    next: { href: "/docs/approve", label: "Review access requests" },
  },
  "ecosystem-setup": {
    summary:
      "Generate a reviewed policy pack and wrap an existing MCP client launcher, with preview, undo and verification built in.",
    steps: [
      "Choose a candidate pack and prepare its runtime.",
      "Preview the client edit with warden wrap --dry-run.",
      "Apply, restart the host, then test one allowed and one denied task.",
    ],
    command:
      "warden wrap --client cursor --scope project --server filesystem --policy /absolute/filesystem.yaml --dry-run",
    caveat:
      "Adapters are fixture-tested, not live host certifications. Workflow verification stays manual.",
    next: { href: "/docs/mcp-gateway", label: "Connect over HTTP" },
  },
  approve: {
    summary:
      "Approve a blocked resource at the terminal instead of stopping the run, with every decision audited.",
    steps: [
      "Add --approve to a warden run command that has a terminal.",
      "Choose once/session/save for network, or save and restart for filesystem.",
      "Check warden logs for the approval event. Timeouts deny.",
    ],
    command:
      "warden run --policy ./policy.yaml --approve -- /usr/bin/node server.js",
    caveat:
      "macOS, Docker and Windows support network approval only; filesystem access stays hard-deny.",
    next: { href: "/docs/faq", label: "Fix a denied request" },
  },
  "install-guard": {
    summary:
      "Review an npm or PyPI release against a cooldown, install hooks and maintainer changes before it reaches a project.",
    steps: [
      "Run warden guard with a package, version and new output folder.",
      "Read the reported checks; --strict blocks missing metadata.",
      "Install only from the reviewed output and keep the cooldown in policy.",
    ],
    command:
      "warden guard npm install is-number@7.0.0 --output ./reviewed-npm --strict",
    caveat:
      "The guard checks the release. It does not judge what the package does when run.",
    next: { href: "/docs/approve", label: "Approve access interactively" },
  },
  "claude-code-hook": {
    summary:
      "Add an advisory PreToolUse hook so Claude Code checks tool requests against your Warden policy.",
    steps: [
      "Create a project policy and install the hook from the project root.",
      "Keep Claude Code's normal permission prompts enabled alongside it.",
      "Uninstall with the same scope to restore the original settings.",
    ],
    command: "warden hook install --policy ./warden.yaml",
    caveat:
      "Advisory only: it runs no OS sandbox and cannot contain a separately launched process.",
    next: { href: "/docs/quickstart", label: "Run under a real sandbox" },
  },
  "mcp-tool-pins": {
    summary:
      "Pin each MCP tool's first definition so a changed description or schema hides the tool instead of silently running.",
    steps: [
      "Give the bridge upstream a stable name and enable pinning.",
      "Use the tool once so its definition becomes the baseline.",
      "Review the hash diff and accept a new definition deliberately.",
    ],
    command:
      "warden connect --pin-server project-files --rules ./rules.json --policy ./warden.yaml",
    caveat:
      "Only connect and serve pin tools. The legacy proxy and warden run do not.",
    next: { href: "/docs/mcp-gateway", label: "Read the gateway rules" },
  },
  cli: {
    summary:
      "Find the command for the job: run a tool, review a policy, connect a client, or inspect the audit log.",
    steps: [
      "Use run for a sandboxed process and trace plus init to draft a policy.",
      "Use wrap, inventory and unwrap to change an MCP client safely.",
      "Use logs and policy-diff to review decisions and changes.",
    ],
    command: "warden --help",
    next: { href: "/docs/schema", label: "Look up policy fields" },
  },
  faq: {
    summary:
      "Match the error you see to its cause and fix, from a missing backend to a denied path.",
    steps: [
      "Find the exact message in the headings below.",
      "Apply the fix named for your OS or policy.",
      "If access is still denied, read warden logs for the resource and reason.",
    ],
    command: "warden logs --tail 20",
    next: { href: "/docs/install", label: "Check platform prerequisites" },
  },
  schema: {
    summary:
      "Look up every policy field, its validation rule, and which backend actually enforces it.",
    steps: [
      "Start with command, filesystem, network and env.",
      "Read the enforced and partial notes before relying on a field.",
      "Preview a policy with warden run --dry-run after editing.",
    ],
    command: "warden run --dry-run --policy ./policy.yaml",
    caveat:
      "Unknown YAML keys are rejected, and some fields are enforced only on specific backends.",
    next: { href: "/docs/write-policy", label: "Write a policy step by step" },
  },
  compatibility: {
    summary:
      "See which of 18 tested MCP servers pass, need conditions, or fail, with the pinned policy behind each verdict.",
    steps: [
      "Find your server in the matrix.",
      "Read its conditions or failure reason before installing.",
      "Use its pinned policy as the starting point for yours.",
    ],
    caveat:
      "A pass is a pinned regression fixture, not a guarantee for every version or host.",
    next: { href: "/docs/security", label: "Read the security model" },
  },
  security: {
    summary:
      "Understand the threat model: what Warden enforces per backend, where enforcement stops, and how to check your own setup.",
    steps: [
      "Read the threats that matter to your workload.",
      "Match each mitigation to the backend you actually run.",
      "Verify with warden doctor --prove and review the audit log.",
    ],
    command: "warden doctor --prove",
    caveat:
      "Egress filtering covers HTTP/HTTPS only, and audit depth varies by backend.",
    next: {
      href: "/docs/testing-platforms",
      label: "Check platform coverage",
    },
  },
  "testing-platforms": {
    summary:
      "Build and exercise Warden's platform backends, and see which capabilities each one was tested for.",
    steps: [
      "Install the OS prerequisites for your backend.",
      "Build the platform binaries and run the fixtures.",
      "Compare results with the documented limits instead of assuming parity.",
    ],
    command: "make build-all",
    next: { href: "/testing", label: "See the current test evidence" },
  },
  architecture: {
    summary:
      "Follow a run from policy parsing to sandbox arguments, egress proxy decisions and audit records.",
    steps: [
      "Read the component map and backend selection table.",
      "Trace the policy flow from load to spawn.",
      "Check the egress and audit paths for what is recorded where.",
    ],
    command: "warden run --dry-run --policy ./policy.yaml",
    caveat:
      "Backend specifics differ. This is the internal design, not a support promise.",
    next: { href: "/docs/security", label: "Read the threat model" },
  },
  "client-proxy": {
    summary:
      "Legacy proxy reference: filters MCP messages and the stdio environment without sandboxing the upstream process.",
    steps: [
      "Write an mcp policy with an upstream, allow_tools and deny_patterns.",
      "Start warden proxy on loopback and point a JSON-RPC client at it.",
      "Watch warden logs for blocked tools and patterns.",
    ],
    command:
      "warden proxy --policy ./mcp-proxy-policy.yaml --listen 127.0.0.1:8765",
    caveat:
      "The upstream process is not filesystem- or network-sandboxed. Wrap it in warden run if it needs isolation.",
    next: { href: "/docs/mcp-gateway", label: "Use the supported gateway" },
  },
  "mcp-gateway": {
    summary:
      "Connect agents over authenticated stdio or Streamable HTTP with one reviewed policy and filtered tool calls.",
    steps: [
      "Write rules for tools, arguments, resources and prompts.",
      "Start connect for stdio or serve for authenticated HTTP on loopback.",
      "Pin definitions and inspect refusals for unsupported protocol features.",
    ],
    command:
      "warden serve --rules ./rules.json --policy ./policy.yaml --token-env WARDEN_GATEWAY_TOKEN --listen 127.0.0.1:8788 -- /absolute/node server.js",
    caveat:
      "The gateway implements a 2025-11-25 subset, and remote providers are not sandboxed.",
    next: { href: "/docs/client-proxy", label: "Compare the legacy proxy" },
  },
  "container-k8s": {
    summary:
      "Translate one policy into Docker hardening flags or Kubernetes SecurityContext and NetworkPolicy manifests.",
    steps: [
      "Keep the policy to explicit paths, hosts and limits.",
      "Render the Docker command or Kubernetes manifests.",
      "Validate the output, then review FQDN and timeout gaps yourself.",
    ],
    command:
      "warden k8s render --policy ./container-policy.yaml --image myapp:latest",
    caveat:
      "Plain Docker and Kubernetes cannot express FQDN egress or timeouts. Enforce them outside the manifest.",
    next: { href: "/docs/schema", label: "Check policy fields" },
  },
  proof: {
    summary:
      "See what the proof harness runs, what each result proves, and how to reproduce it on Linux.",
    steps: [
      "Run warden doctor --prove for a local containment check.",
      "Use the Linux proof script for a detailed fixture report.",
      "Read the known gaps alongside the passing rows.",
    ],
    command: "bash testdata/proof/run-proof.sh ./warden",
    next: { href: "/testing", label: "See platform test evidence" },
  },
  contributing: {
    summary:
      "Pick a useful contribution, build the Go project, and keep the pull request scoped to one roadmap item.",
    steps: [
      "Choose a backend, test server or schema review task.",
      "Build, vet and test locally, and cross-build changed shared code.",
      "Open a narrow pull request with its test evidence.",
    ],
    command: "go build ./... && go vet ./... && go test ./...",
  },
  license: {
    summary:
      "Warden is MIT-licensed: use, modify and redistribute it while keeping the copyright and permission notice.",
    steps: [
      "Include the copyright and permission notice with substantial copies.",
      "No warranty is provided. Read the full text below.",
    ],
  },
  "zero-config": {
    summary:
      "Launch the reviewed Filesystem MCP server on Linux with no policy file, granting one read-only directory.",
    steps: [
      "Install the beta CLI and run warden doctor --prove.",
      "Start the server, optionally passing the folder to share.",
      "Keep the data read-only; a bundled version change asks for approval.",
    ],
    command: "warden run npx @modelcontextprotocol/server-filesystem ./shared",
    caveat:
      "The running server gets no network grant and can only read the selected directory.",
    next: { href: "/docs/install", label: "Install Warden first" },
  },
};
