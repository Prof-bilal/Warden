import Link from "next/link";
import EcosystemShell from "@/components/EcosystemShell";
import CodeBlock from "@/components/CodeBlock";
import Panel from "@/components/bp/Panel";
import StatRow from "@/components/bp/StatRow";
import SectionMarker from "@/components/bp/SectionMarker";
import { createMetadata } from "@/lib/seo";

export const metadata = createMetadata({
  title: "Warden protection boundary and evidence",
  description:
    "Six ways to place Warden in front of an MCP server, what each boundary covers, and the evidence level behind it.",
  path: "/protection",
});

const posture: [string, string][] = [
  ["6", "execution modes mapped"],
  ["0", "implicit grants"],
  ["2025-11-25", "gateway protocol subset"],
  ["4", "evidence levels"],
];

const modes = [
  {
    mode: "warden connect / serve",
    tag: "Local",
    boundary: "Managed process and routed MCP connection",
    controls:
      "Digest-pinned sandbox with tool, argument, resource and prompt rules. Definition pins are optional.",
    limits: [
      "2025-11-25 request/response subset; unsupported capabilities are refused.",
      "Native platform and live host coverage still need a per-workflow check.",
    ],
  },
  {
    mode: "warden serve",
    tag: "Remote",
    boundary: "Routed MCP traffic",
    controls:
      "Bearer authentication, separate upstream credentials, bounded sessions, filtered discovery and calls.",
    limits: [
      "The provider’s process and filesystem are not sandboxed.",
      "No automatic upstream OAuth, MRTR, tasks or subscriptions.",
      "One policy and credential context per gateway instance.",
    ],
  },
  {
    mode: "warden run",
    tag: "Local process",
    boundary: "OS-enforced sandbox",
    controls:
      "Explicit file, egress and environment grants. Launch fails closed when the backend cannot enforce them.",
    limits: [
      "A backend is required; there is no unsandboxed retry.",
      "Runtime mounts and scratch directories sit outside your data grants.",
      "Allowed API actions still require provider-side privileges.",
    ],
  },
  {
    mode: "warden wrap",
    tag: "Config edit",
    boundary: "Client launcher",
    controls:
      "Rewrites only command and args, runs an inert probe before writing, and keeps an undo record.",
    limits: [
      "Not an MCP workflow test; restart the host and check a real task.",
      "Remote entries cannot gain process isolation through a config edit.",
    ],
  },
  {
    mode: "warden proxy",
    tag: "Legacy",
    boundary: "Custom TCP listener",
    controls:
      "Tool-name and content filtering plus upstream environment allowlisting.",
    limits: [
      "A separate legacy command; its listener is not a Streamable HTTP endpoint.",
      "Local upstreams are not OS-sandboxed by the proxy itself.",
      "Only HTTP/HTTPS traffic can be filtered.",
    ],
  },
  {
    mode: "warden trace",
    tag: "Observe",
    boundary: "One workload",
    controls:
      "Records accesses and proposes a candidate policy for review.",
    limits: [
      "Runs unsandboxed: use trusted code, disposable data and fake credentials.",
      "Observation suggests grants; it does not prove safety.",
    ],
  },
];

const levels = [
  {
    n: "01",
    title: "Metadata reviewed",
    body: "The upstream and version are identified and recorded.",
    gap: "Identifying a release tests no code.",
  },
  {
    n: "02",
    title: "Fixture checked",
    body: "Policy parsing and configuration transformations pass deterministic checks.",
    gap: "A fixture is not a live server or host.",
  },
  {
    n: "03",
    title: "Backend exercised",
    body: "A real sandbox allows and blocks representative operations.",
    gap: "Representative operations are not the whole workflow.",
  },
  {
    n: "04",
    title: "Workflow verified",
    body: "A pinned server and client complete the real task and denial checks on the advertised platform.",
    gap: "One host/OS/version combination, at one point in time.",
  },
];

const gaps = [
  {
    label: "Egress scope",
    body: "The enforced proxy filters HTTP/HTTPS. Raw TCP and UDP cannot be filtered by it, and a host allowlist is not a port policy.",
    href: "/docs/security",
    link: "Security model",
  },
  {
    label: "Protocol scope",
    body: "The gateway serves a 2025-11-25 request/response subset. Newer protocol eras and MRTR are refused, not emulated.",
    href: "/docs/mcp-gateway",
    link: "Gateway boundary",
  },
  {
    label: "Audit coverage",
    body: "Audit depth depends on the backend. A Windows file denial appears as an absent allowed operation, and a policy fixture is not fresh end-to-end evidence.",
    href: "/testing",
    link: "Platform test evidence",
  },
  {
    label: "Unsandboxed helpers",
    body: "Trace observes a workload without a sandbox, and proxy upstreams are not OS-sandboxed. Wrapping a remote entry never isolates its process.",
    href: "/docs/cli",
    link: "CLI reference",
  },
];

export default function Page() {
  return (
    <EcosystemShell
      active="/protection"
      eyebrow="Boundary & evidence"
      title="Know what your connection protects."
      description="Six ways to place Warden in front of an MCP server. Each protects a different boundary — and leaves something outside it. Protection follows the managed process and the routed connection, not unrelated shell tools or a remote provider’s machine."
    >
      <StatRow
        stats={posture}
        className="border border-hair sm:grid-cols-2 lg:grid-cols-4"
      />

      <section aria-labelledby="modes-title" className="mt-14">
        <SectionMarker index="01" label="Boundary map" />
        <h2
          id="modes-title"
          className="mt-3 font-mono text-[1.35rem] font-semibold leading-[1.2] text-offwhite"
        >
          Pick the mode, then read the edge.
        </h2>
        <p className="mt-2 max-w-2xl font-sans text-[14px] leading-[1.75] text-muted">
          The control surface changes with the mode. A sandboxed process is not
          the same boundary as a filtered connection, and a configuration edit
          grants neither.
        </p>

        <div className="mt-6 grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {modes.map(({ mode, tag, boundary, controls, limits }) => (
            <Panel
              key={mode}
              label={<span className="text-[11px] normal-case tracking-normal text-offwhite">{mode}</span>}
              meta={
                <span className="shrink-0 border border-hair px-1.5 py-0.5 font-mono text-[9px] uppercase tracking-micro text-muted">
                  {tag}
                </span>
              }
              className="border border-hair"
            >
              <p className="font-mono text-[9.5px] uppercase tracking-micro text-muted">
                Boundary
              </p>
              <p className="mt-1.5 text-[13px] leading-relaxed text-paper">
                {boundary}
              </p>

              <p className="mt-4 font-mono text-[9.5px] uppercase tracking-micro text-muted">
                Controls
              </p>
              <p className="mt-1.5 text-[13px] leading-relaxed text-muted">
                {controls}
              </p>

              <div className="mt-4 border-t border-hair-soft pt-3">
                <p className="font-mono text-[9.5px] uppercase tracking-micro text-offwhite">
                  Does not cover
                </p>
                <ul className="mt-2 space-y-1.5">
                  {limits.map((limit) => (
                    <li
                      key={limit}
                      className="flex gap-2 text-[12px] leading-[1.6] text-muted"
                    >
                      <span aria-hidden="true" className="mt-px shrink-0 text-deny">
                        –
                      </span>
                      <span>{limit}</span>
                    </li>
                  ))}
                </ul>
              </div>
            </Panel>
          ))}
        </div>
      </section>

      <section aria-labelledby="evidence-title" className="mt-14">
        <SectionMarker index="02" label="Evidence" />
        <h2
          id="evidence-title"
          className="mt-3 font-mono text-[1.35rem] font-semibold leading-[1.2] text-offwhite"
        >
          Four levels. One claim at a time.
        </h2>
        <p className="mt-2 max-w-2xl font-sans text-[14px] leading-[1.75] text-muted">
          Evidence has levels, and a lower level does not imply a higher one.
          Each claim on this site should point to the level it actually reached.
        </p>

        <div className="mt-6 grid gap-6 lg:grid-cols-[1.05fr_0.95fr]">
          <ol className="min-w-0 border border-hair bg-cell">
            {levels.map(({ n, title, body, gap }, i) => (
              <li
                key={n}
                className={`p-5 ${i > 0 ? "border-t border-hair" : ""}`}
              >
                <div className="flex items-baseline gap-3">
                  <span className="font-mono text-[10px] text-acid">{n}</span>
                  <h3 className="font-mono text-[13px] font-semibold text-offwhite">
                    {title}
                  </h3>
                </div>
                <p className="mt-2 pl-7 text-[13px] leading-relaxed text-muted">
                  {body}
                </p>
                <p className="mt-1.5 pl-7 text-[11.5px] leading-relaxed text-muted/80">
                  Does not prove: {gap}
                </p>
              </li>
            ))}
          </ol>

          <div className="min-w-0 border border-hair bg-cell p-6">
            <h3 className="font-mono text-[1.1rem] font-semibold text-offwhite">
              Run the checks yourself
            </h3>
            <p className="mt-3 text-sm leading-relaxed text-muted">
              Applying a wrapper probes the selected sandbox with an inert
              Warden process before writing. It never starts the target server
              for that readiness check, and failure leaves the configuration
              unchanged.
            </p>
            <CodeBlock className="mt-5">
              {[
                "warden doctor --prove",
                "warden wrap --client cursor --scope project --server filesystem --policy /absolute/filesystem.yaml --dry-run",
                "warden inventory --client cursor --scope project",
              ].join("\n")}
            </CodeBlock>
            <p className="mt-4 text-sm leading-relaxed text-muted">
              After restart, verify one allowed task and one denied task. A
              configured wrapper stays marked “workflow unverified” in the CLI
              inventory until evidence exists.
            </p>
            <Link
              href="/docs/ecosystem-setup"
              className="mt-4 inline-block text-sm text-blueprint underline underline-offset-4"
            >
              Read the verification guide →
            </Link>
          </div>
        </div>
      </section>

      <section aria-labelledby="gaps-title" className="mt-14">
        <SectionMarker index="03" label="Open gaps" />
        <h2
          id="gaps-title"
          className="mt-3 font-mono text-[1.35rem] font-semibold leading-[1.2] text-offwhite"
        >
          What stays outside the boundary.
        </h2>
        <p className="mt-2 max-w-2xl font-sans text-[14px] leading-[1.75] text-muted">
          These are known edges, not footnotes. Review them against the backend
          and host you actually run.
        </p>

        <div className="mt-6 grid gap-3 md:grid-cols-2">
          {gaps.map(({ label, body, href, link }) => (
            <div key={label} className="border border-hair bg-cell p-5">
              <p className="font-mono text-[9.5px] uppercase tracking-micro text-offwhite">
                {label}
              </p>
              <p className="mt-2 text-[13px] leading-relaxed text-muted">
                {body}
              </p>
              <Link
                href={href}
                className="mt-3 inline-block text-[12px] text-blueprint underline underline-offset-4"
              >
                {link} →
              </Link>
            </div>
          ))}
        </div>
      </section>

      <div className="mt-10 flex flex-wrap gap-x-6 gap-y-2 border-t border-hair pt-5 text-sm">
        <Link href="/docs/security" className="text-blueprint">
          Read the security model →
        </Link>
        <Link href="/testing" className="text-blueprint">
          See platform test evidence →
        </Link>
        <Link href="/docs/mcp-gateway" className="text-blueprint">
          Review the gateway boundary →
        </Link>
      </div>
    </EcosystemShell>
  );
}
