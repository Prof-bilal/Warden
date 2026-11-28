import type { Metadata } from "next";
import type { ReactNode } from "react";
import { SITE_URL } from "@/lib/seo";
import JsonLd from "@/components/JsonLd";
import { breadcrumbSchema } from "@/lib/schema";
import Link from "next/link";
import PageShell from "@/components/PageShell";
import PageHeader from "@/components/bp/PageHeader";
import {
  AUDIT_SUMMARY,
  GO_CHECKS,
  HARNESS,
  RUN_DATE,
  TEST_FUNCTION_COUNT,
} from "@/lib/testing-evidence";

const DESCRIPTION =
  "Warden beta.12 native sandbox checks by platform, with links to CI runs, skipped checks, and the historical Linux proof.";

export const metadata: Metadata = {
  title: { absolute: "Warden test proof, by platform." },
  description: DESCRIPTION,
  alternates: {
    canonical: `${SITE_URL}/testing`,
  },
  openGraph: {
    title: "Warden test proof, by platform.",
    description: DESCRIPTION,
    url: `${SITE_URL}/testing`,
    images: [
      {
        url: `${SITE_URL}/og-image.png`,
        width: 1200,
        height: 630,
        alt: "Warden test proof, by platform.",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: "Warden test proof, by platform.",
    description: DESCRIPTION,
    images: [`${SITE_URL}/og-image.png`],
  },
};

type Status = "CI proof passed" | "Some checks skipped" | "Historical run";

const PLATFORMS: {
  name: string;
  backend: string;
  status: Status;
  note: string;
  evidence: string;
  commands: { label: string; cmd: string }[];
}[] = [
  {
    name: "Linux",
    backend: "BubbleWrap (bwrap)",
    status: "CI proof passed",
    note: "Beta.12 Ubuntu CI passed native containment and the sanitized workspace check. The Docker and public registry benchmarks were skipped in this run.",
    evidence: "https://github.com/Prof-bilal/Warden/actions/runs/45361687931/job/138333061828",
    commands: [
      { label: "Install", cmd: "sudo apt install bubblewrap strace" },
      { label: "Build", cmd: "go build -o warden ./cmd/warden" },
      { label: "Prove", cmd: "warden doctor --prove" },
    ],
  },
  {
    name: "Docker",
    backend: "Docker fallback on Linux x64",
    status: "Historical run",
    note: "The October 14, 2026 development build passed 8/8 proof checks on a Linux host. The beta.12 CI run linked above skipped its Docker benchmark.",
    evidence: "https://github.com/Prof-bilal/Warden/blob/v0.2.0-beta.12/warden-starter/warden/docs/verification/e2e-proof-results.md",
    commands: [
      { label: "Install", cmd: "Install Docker Desktop or Docker Engine" },
      { label: "Pull image", cmd: "docker pull alpine:3.20" },
      { label: "Test", cmd: "go test ./internal/sandbox/docker/ -count=1" },
    ],
  },
  {
    name: "macOS",
    backend: "Seatbelt (sandbox-exec)",
    status: "CI proof passed",
    note: "Beta.12 hosted macOS CI passed native containment, MCP gateway lifecycle, and Seatbelt integration checks. The public registry benchmark was skipped.",
    evidence: "https://github.com/Prof-bilal/Warden/actions/runs/45361687931/job/138333061838",
    commands: [
      { label: "Install", cmd: "No installation needed (built into macOS)" },
      { label: "Prove", cmd: "warden doctor --prove" },
    ],
  },
  {
    name: "Windows",
    backend: "AppContainer + WFP",
    status: "Some checks skipped",
    note: "Beta.12 Windows Server 2022 CI passed native containment. The hosted runner could not open a WFP engine session, so it skipped the native MCP gateway smoke test. The public registry benchmark was also skipped.",
    evidence: "https://github.com/Prof-bilal/Warden/actions/runs/45361687931/job/138333061916",
    commands: [
      { label: "Prove", cmd: "warden doctor --prove" },
    ],
  },
];

const STATUS_STYLE: Record<Status, { box: string; dot: string }> = {
  "CI proof passed": {
    box: "border-hair bg-ink-900 text-offwhite",
    dot: "bg-offwhite",
  },
  "Some checks skipped": {
    box: "border-progress/30 bg-progress-subtle text-progress",
    dot: "bg-progress",
  },
  "Historical run": {
    box: "border-hair bg-void text-muted",
    dot: "bg-offwhite/20",
  },
};

const TH =
  "px-4 py-3 text-left font-mono text-[9.5px] uppercase tracking-micro text-muted";
const TD = "px-4 py-2.5 text-[12.5px] text-paper";

function Badge({ children, tone }: { children: ReactNode; tone: "pass" | "block" }) {
  return (
    <span
      className={
        "inline-flex items-center gap-1 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase tracking-micro " +
        (tone === "pass" ? "bg-offwhite text-void" : "border border-hair bg-cell text-offwhite")
      }
    >
      {children}
    </span>
  );
}

export default function TestingPage() {
  const { steps } = HARNESS;
  const stepsPass = steps.filter((s) => s.observed === s.expected).length;
  const auditBlocked = AUDIT_SUMMARY.file.blocked + AUDIT_SUMMARY.network.blocked;
  const auditAllowed = AUDIT_SUMMARY.file.allowed + AUDIT_SUMMARY.network.allowed;

  return (
    <PageShell>
      <JsonLd
        data={breadcrumbSchema([
          { name: "Home", url: `${SITE_URL}/` },
          { name: "Testing", url: `${SITE_URL}/testing` },
        ])}
      />

      <PageHeader eyebrow="Test proof" title="Warden test proof, by platform.">
        <p className="mt-4 max-w-2xl font-sans text-[14.5px] leading-[1.75] text-muted">
          The native CI results are from the November 24, 2026 run for
          v0.2.0-beta.12. The Docker result and detailed Linux harness below are
          earlier snapshots.
        </p>
        <div className="mt-8 flex flex-wrap gap-3">
          <Link
            href="/docs/testing-platforms"
            className="rounded-md site-cta px-5 py-2.5 font-sans text-[13px] font-semibold transition-colors"
          >
            Full testing guide
          </Link>
          <Link
            href="/docs/quickstart"
            className="rounded-md border border-hair bg-cell px-5 py-2.5 font-sans text-[13px] font-semibold text-paper transition-colors hover:border-offwhite/20"
          >
            Quickstart
          </Link>
        </div>
      </PageHeader>

      {/* platforms */}
      <section className="border-b border-hair px-6 py-12 md:py-14">
        <div className="grid grid-cols-1 gap-px border border-hair bg-hair md:grid-cols-2">
          {PLATFORMS.map((p) => (
            <div key={p.name} className="bg-cell p-5 md:p-6">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h3 className="font-mono text-[15px] font-semibold text-offwhite">
                  {p.name}
                </h3>
                <span
                  className={
                    "flex items-center gap-1.5 border px-2.5 py-1 font-mono text-[10px] uppercase tracking-micro " +
                    STATUS_STYLE[p.status].box
                  }
                >
                  <span className={"h-1.5 w-1.5 rounded-full " + STATUS_STYLE[p.status].dot} />
                  {p.status}
                </span>
              </div>
              <p className="mt-2 inline-block border border-hair bg-void px-2 py-0.5 font-mono text-[11px] text-paper">
                {p.backend}
              </p>
              <p className="mt-3 font-sans text-[12.5px] leading-[1.7] text-muted">
                {p.note}
              </p>
              <a href={p.evidence} className="mt-2 inline-block text-xs text-acid underline underline-offset-4">
                View {p.name} test evidence
              </a>
              <div className="mt-4 space-y-2">
                {p.commands.map((c) => (
                  <div key={c.label} className="flex items-start gap-3">
                    <span className="mt-0.5 w-20 shrink-0 font-mono text-[9px] uppercase tracking-micro text-muted">
                      {c.label}
                    </span>
                    <code className="block min-w-0 flex-1 break-words bg-void px-2.5 py-1.5 font-mono text-[11.5px] text-acid">
                      {c.cmd}
                    </code>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </section>

      {/* Linux proof harness */}
      <section className="border-b border-hair px-6 py-12 md:py-14">
        <div className="border border-hair bg-cell">
          <div className="flex flex-wrap items-center gap-3 border-b border-hair px-5 py-4">
            <h2 className="font-mono text-[14px] font-semibold text-offwhite">
              Linux proof harness
            </h2>
            <span className="rounded-full border border-hair bg-ink-900 px-2.5 py-0.5 font-mono text-[10px] uppercase tracking-micro text-offwhite">
              {stepsPass}/{HARNESS.stepsPassed + HARNESS.stepsFailed} steps pass
            </span>
          </div>
          <p className="border-b border-hair px-5 py-4 font-sans text-[12.5px] leading-[1.75] text-muted">
            Run <span className="text-paper">{HARNESS.runId}</span> on {HARNESS.platform} (
            {HARNESS.backend}). The positive control (the target process starts) is{" "}
            {HARNESS.positiveControl}, and the run exited with code {HARNESS.runExit}. Each
            step&apos;s observed result is compared with its expected result.
          </p>
          <div tabIndex={0} className="overflow-x-auto">
            <table className="w-full min-w-[36rem] border-collapse text-left">
              <thead>
                <tr className="border-b border-hair bg-void/60">
                  <th className={TH}>Step</th>
                  <th className={TH}>What it checks</th>
                  <th className={TH}>Expected</th>
                  <th className={TH}>Observed</th>
                  <th className={TH + " text-center"}>Result</th>
                </tr>
              </thead>
              <tbody>
                {steps.map((s) => {
                  const ok = s.observed === s.expected;
                  return (
                    <tr
                      key={s.step}
                      className="border-b border-hair transition-colors last:border-b-0 hover:bg-offwhite/[0.03]"
                    >
                      <td className={TD + " font-mono text-[11.5px]"}>{s.step}</td>
                      <td className={TD}>{s.what}</td>
                      <td className={TD + " text-muted"}>{s.expected}</td>
                      <td className={TD + " text-muted"}>{s.observed}</td>
                      <td className="px-4 py-2.5 text-center">
                        <Badge tone={ok ? "pass" : "block"}>{ok ? "PASS" : "FAIL"}</Badge>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      </section>

      {/* Go checks */}
      <section className="border-b border-hair px-6 py-12 md:py-14">
        <div className="border border-hair bg-cell">
          <div className="flex flex-wrap items-center gap-3 border-b border-hair px-5 py-4">
            <h2 className="font-mono text-[14px] font-semibold text-offwhite">
              Go build, vet and test
            </h2>
            <span className="rounded-full border border-hair bg-ink-900 px-2.5 py-0.5 font-mono text-[10px] uppercase tracking-micro text-offwhite">
              {TEST_FUNCTION_COUNT} test functions
            </span>
          </div>
          <p className="border-b border-hair px-5 py-4 font-sans text-[12.5px] leading-[1.75] text-muted">
            Project checks from AGENTS.md, run on {RUN_DATE} on Linux. The suite runs
            serially (<code className="text-acid">-p 1</code>); parallel runs can exhaust
            the process limit and fail for reasons unrelated to Warden.
          </p>
          <div tabIndex={0} className="overflow-x-auto">
            <table className="w-full min-w-[36rem] border-collapse text-left">
              <thead>
                <tr className="border-b border-hair bg-void/60">
                  <th className={TH}>Check</th>
                  <th className={TH}>Exit</th>
                  <th className={TH}>Result</th>
                </tr>
              </thead>
              <tbody>
                {GO_CHECKS.map((g) => (
                  <tr
                    key={g.check}
                    className="border-b border-hair transition-colors last:border-b-0 hover:bg-offwhite/[0.03]"
                  >
                    <td className={TD + " font-mono text-[11.5px]"}>{g.check}</td>
                    <td className={TD}>
                      <Badge tone={g.exit === 0 ? "pass" : "block"}>
                        {g.exit === 0 ? "0 PASS" : `${g.exit} FAIL`}
                      </Badge>
                    </td>
                    <td className={TD + " text-muted"}>{g.result}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </section>

      {/* Audit log */}
      <section className="border-b border-hair px-6 py-12 md:py-14">
        <div className="border border-hair bg-cell p-5 md:p-6">
          <h2 className="font-mono text-[14px] font-semibold text-offwhite">
            Audit log from the proof run
          </h2>
          <p className="mt-2 font-sans text-[12.5px] leading-[1.75] text-muted">
            The Linux harness recorded {AUDIT_SUMMARY.total} audit entries in this
            run. Audit coverage varies by backend. See the{" "}
            <Link href="/docs/security" className="text-acid underline">security model</Link>.
          </p>
          <div className="mt-5 grid gap-px border border-hair bg-hair sm:grid-cols-3">
            <div className="bg-void p-4">
              <p className="font-mono text-[9px] uppercase tracking-micro text-muted">
                Allowed
              </p>
              <p className="mt-1 font-mono text-[22px] font-semibold text-acid">
                {auditAllowed}
              </p>
            </div>
            <div className="bg-void p-4">
              <p className="font-mono text-[9px] uppercase tracking-micro text-muted">
                Blocked
              </p>
              <p className="mt-1 font-mono text-[22px] font-semibold text-deny">
                {auditBlocked}
              </p>
            </div>
            <div className="bg-void p-4">
              <p className="font-mono text-[9px] uppercase tracking-micro text-muted">
                File / network
              </p>
              <p className="mt-1 font-mono text-[12px] text-paper">
                File {AUDIT_SUMMARY.file.allowed} allowed · {AUDIT_SUMMARY.file.blocked} blocked
              </p>
              <p className="font-mono text-[12px] text-paper">
                Network {AUDIT_SUMMARY.network.allowed} allowed ·{" "}
                {AUDIT_SUMMARY.network.blocked} blocked
              </p>
            </div>
          </div>
        </div>
      </section>

      <section className="px-6 py-10">
        <div className="flex flex-wrap gap-6 font-mono text-[11px] uppercase tracking-micro">
          <Link href="/docs/testing-platforms" className="text-acid transition-colors hover:text-acid-bright">
            Full testing guide
          </Link>
          <Link href="/docs/install" className="text-acid transition-colors hover:text-acid-bright">
            Install guide
          </Link>
          <Link href="/docs/quickstart" className="text-acid transition-colors hover:text-acid-bright">
            Quickstart
          </Link>
        </div>
      </section>
    </PageShell>
  );
}
