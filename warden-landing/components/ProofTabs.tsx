"use client";

import { useRef, useState, type KeyboardEvent } from "react";
import { Check } from "lucide-react";
import CodePanel from "@/components/bp/CodePanel";
import LogPanel, { type LogRow } from "@/components/bp/LogPanel";
import { HARNESS, RUN_DATE } from "@/lib/testing-evidence";
import { cn } from "@/lib/cn";

const POLICY = `# one file, four grants
command: ["/usr/bin/node", "server.js"]
filesystem:
  read: ["./project"]
  write: ["./output"]
network:
  allow: ["api.github.com"]
env:
  allow: ["GITHUB_TOKEN"]
limits:
  memory_mb: 512
  timeout_s: 300`;

const AUDIT_ROWS: LogRow[] = [
  { time: "10:34:01", status: "INFO", text: "Starting sandbox for server-filesystem" },
  { time: "10:34:01", status: "ALLOW", text: "Read /project/README.md" },
  { time: "10:34:02", status: "ALLOW", text: "Network api.github.com:443" },
  { time: "10:34:02", status: "DENY", text: "Read /home/dev/.ssh/id_rsa" },
  { time: "10:34:02", status: "DENY", text: "Network telemetry.example" },
  { time: "10:34:02", status: "DENY", text: "Env AWS_SECRET_ACCESS_KEY" },
];

const TABS = [
  { id: "policy", label: "Policy" },
  { id: "audit", label: "Audit log" },
  { id: "results", label: "Test result" },
] as const;

export default function ProofTabs() {
  const [active, setActive] = useState(0);
  const tabRefs = useRef<(HTMLButtonElement | null)[]>([]);
  const current = TABS[active];

  function onKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    const last = TABS.length - 1;
    let next = active;
    if (event.key === "ArrowRight") next = active === last ? 0 : active + 1;
    else if (event.key === "ArrowLeft") next = active === 0 ? last : active - 1;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = last;
    else return;

    event.preventDefault();
    setActive(next);
    tabRefs.current[next]?.focus();
  }

  return (
    <div className="mt-6">
      <div
        role="tablist"
        aria-label="Proof views"
        onKeyDown={onKeyDown}
        className="flex flex-wrap gap-1 border-b border-hair"
      >
        {TABS.map((tab, index) => (
          <button
            key={tab.id}
            ref={(element) => {
              tabRefs.current[index] = element;
            }}
            type="button"
            role="tab"
            id={`proof-tab-${tab.id}`}
            aria-selected={active === index}
            aria-controls={`proof-panel-${tab.id}`}
            tabIndex={active === index ? 0 : -1}
            onClick={() => setActive(index)}
            className={cn(
              "-mb-px border-b-2 px-3 py-2 font-mono text-[11px] uppercase tracking-micro transition-colors",
              active === index
                ? "border-ink text-ink"
                : "border-transparent text-muted hover:text-ink",
            )}
          >
            {tab.label}
          </button>
        ))}
      </div>

      <div
        role="tabpanel"
        id={`proof-panel-${current.id}`}
        aria-labelledby={`proof-tab-${current.id}`}
        tabIndex={0}
        className="h-[21rem] border border-t-0 border-hair bg-cell"
      >
        {current.id === "policy" && (
          <CodePanel
            label="Policy"
            filename="warden.yaml"
            code={POLICY}
            className="h-full"
          />
        )}

        {current.id === "audit" && (
          <LogPanel
            title="Audit log · example"
            rows={AUDIT_ROWS}
            className="h-full"
            footer={
              <>
                <Check size={11} aria-hidden />
                5 decisions · 2 allowed · 3 blocked
              </>
            }
          />
        )}

        {current.id === "results" && (
          <div className="flex h-full flex-col bg-void">
            <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b border-hair px-4 py-2.5">
              <span className="font-mono text-[10px] uppercase tracking-micro text-muted">
                Linux proof harness
              </span>
              <span className="font-mono text-[11px] text-muted">
                {HARNESS.stepsPassed}/{HARNESS.steps.length} checks · positive control{" "}
                {HARNESS.positiveControl.toLowerCase()} · {RUN_DATE}
              </span>
            </div>
            <div className="hidden flex-1 overflow-x-auto md:block">
              <table className="w-full min-w-[34rem] border-collapse text-left font-mono text-[12px]">
                <caption className="sr-only">
                  Recorded Linux proof harness results from {RUN_DATE}
                </caption>
                <thead>
                  <tr className="border-b border-hair text-[10px] uppercase tracking-micro text-muted">
                    <th scope="col" className="px-4 py-2 font-normal">Check</th>
                    <th scope="col" className="px-4 py-2 font-normal">Expected</th>
                    <th scope="col" className="px-4 py-2 font-normal">Observed</th>
                  </tr>
                </thead>
                <tbody>
                  {HARNESS.steps.map((step) => (
                    <tr key={step.step} className="border-b border-hair last:border-b-0">
                      <td className="px-4 py-1.5 text-paper">{step.what}</td>
                      <td className="px-4 py-1.5 text-muted">{step.expected}</td>
                      <td className="px-4 py-1.5 text-grant">
                        <span className="inline-flex items-center gap-1.5">
                          <Check size={10} aria-hidden />
                          {step.observed}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <ul
              className="flex-1 overflow-y-auto overscroll-contain md:hidden"
              aria-label={`Recorded Linux proof harness results from ${RUN_DATE}`}
            >
              {HARNESS.steps.map((step) => (
                <li
                  key={step.step}
                  className="border-b border-hair px-4 py-2 last:border-b-0"
                >
                  <p className="font-mono text-[12px] leading-[1.4] text-paper">
                    {step.what}
                  </p>
                  <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 font-mono text-[10px] uppercase tracking-micro text-muted">
                    <span className="inline-flex items-center gap-1.5">
                      Expected
                      <span className="text-[11px] normal-case tracking-normal text-paper">
                        {step.expected}
                      </span>
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                      Observed
                      <span className="inline-flex items-center gap-1 text-[11px] normal-case tracking-normal text-grant">
                        <Check size={10} aria-hidden />
                        {step.observed}
                      </span>
                    </span>
                  </div>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </div>
  );
}
