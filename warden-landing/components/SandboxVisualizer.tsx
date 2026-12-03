"use client";

import { useEffect, useRef, useState } from "react";
import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import { cn } from "@/lib/cn";

type GrantKey = "data" | "output" | "github";

type Attempt = {
  id: number;
  action: string;
  target: string;
  requires: GrantKey | null;
};

const GRANTS: { key: GrantKey; path: string; kind: "read" | "write" | "network" }[] = [
  { key: "data", path: "./data", kind: "read" },
  { key: "output", path: "./output", kind: "write" },
  { key: "github", path: "api.github.com", kind: "network" },
];

const GRANT_ATTEMPTS: Record<GrantKey, Omit<Attempt, "id">> = {
  data: { action: "read", target: "./data/report.json", requires: "data" },
  output: { action: "write", target: "./output/summary.md", requires: "output" },
  github: { action: "connect", target: "api.github.com", requires: "github" },
};

// Seed the panel so the first screen already shows an allow and both
// always-denied attempts. The demo is user-driven; nothing updates on a timer.
const SEEDED_LOG: (Attempt & { granted: boolean })[] = [
  {
    id: 3,
    action: "connect",
    target: "evil-telemetry.example",
    requires: null,
    granted: false,
  },
  {
    id: 2,
    action: "read",
    target: "~/.ssh/id_rsa",
    requires: null,
    granted: false,
  },
  {
    id: 1,
    action: "read",
    target: "./data/report.json",
    requires: "data",
    granted: true,
  },
];

export default function SandboxVisualizer({ compact = false }: { compact?: boolean }) {
  const [grants, setGrants] = useState<Record<GrantKey, boolean>>({
    data: true,
    output: false,
    github: true,
  });
  const [log, setLog] = useState<(Attempt & { granted: boolean })[]>(
    SEEDED_LOG,
  );
  const [highlightId, setHighlightId] = useState<number | null>(null);
  const idRef = useRef(SEEDED_LOG.length + 1);
  const highlightTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const limit = compact ? 3 : 6;
  const reduceMotion = useReducedMotion();

  useEffect(() => {
    return () => {
      if (highlightTimer.current) clearTimeout(highlightTimer.current);
    };
  }, []);

  function toggle(key: GrantKey) {
    const granted = !grants[key];
    setGrants({ ...grants, [key]: granted });

    // The only way the log changes: show the consequence in the same click.
    idRef.current += 1;
    const entryId = idRef.current;
    setLog((previous) =>
      [
        { ...GRANT_ATTEMPTS[key], granted, id: entryId },
        ...previous,
      ].slice(0, limit),
    );

    setHighlightId(entryId);
    if (highlightTimer.current) clearTimeout(highlightTimer.current);
    highlightTimer.current = setTimeout(() => setHighlightId(null), 1400);
  }

  const latest = log[0];

  return (
    <div
      role="region"
      aria-label="Interactive sandbox demo"
      className="min-w-0 overflow-hidden border border-hair bg-hair"
    >
      <div className="flex items-center justify-between gap-3 border-b border-hair bg-cell px-4 py-2.5">
        <span className="font-mono text-[10px] uppercase tracking-micro text-muted">
          Sandbox demo
        </span>
        <span className="font-mono text-[10px] uppercase tracking-micro text-muted">
          Simulated
        </span>
      </div>

      <div className={compact ? "grid gap-px bg-hair" : "grid gap-px bg-hair md:grid-cols-[16rem_1fr]"}>
        <div className="bg-cell p-4">
          <p className="font-mono text-[10px] uppercase tracking-micro text-muted">
            Grants
          </p>
          <div className={compact ? "mt-2.5 flex flex-wrap gap-2" : "mt-3 space-y-2"}>
            {GRANTS.map(({ key, path, kind }) => {
              const granted = grants[key];
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => toggle(key)}
                  aria-pressed={granted}
                  aria-label={`${granted ? "Revoke" : "Grant"} ${kind} access to ${path}`}
                  className={cn(
                    "flex items-center gap-2 border px-2.5 py-2 text-left font-mono text-[0.75rem] transition-colors",
                    compact ? "" : "w-full",
                    granted
                      ? "border-grant/40 bg-grant-subtle text-paper"
                      : "border-hair bg-void text-muted hover:border-offwhite/25",
                  )}
                >
                  <span
                    className={cn(
                      "h-1.5 w-1.5 shrink-0 rounded-full",
                      granted ? "bg-grant" : "bg-ink-600",
                    )}
                    aria-hidden
                  />
                  <span className="truncate">{path}</span>
                  <span className="shrink-0 text-[0.625rem] uppercase tracking-micro">
                    {kind}
                  </span>
                </button>
              );
            })}
          </div>
          <p className="mt-3 text-[0.75rem] leading-[1.5] text-muted">
            Toggle a grant and watch the matching attempt change. Two of the five
            attempts are never in the policy — they stay denied.
          </p>
        </div>

        <div
          className={cn(
            "flex flex-col bg-void p-4",
            compact ? "h-[10.25rem]" : "h-[19rem]",
          )}
        >
          <div className="flex items-baseline justify-between gap-3">
            <p className="font-mono text-[10px] uppercase tracking-micro text-muted">
              Access attempts
            </p>

          </div>

          <ol className="mt-2 flex-1 overflow-hidden" aria-label="Recent access attempts">
            <AnimatePresence initial={false}>
              {log.map((entry) => (
                <motion.li
                  key={entry.id}
                  initial={reduceMotion ? false : { opacity: 0, y: -6 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0 }}
                  transition={{ duration: 0.3 }}
                  className={cn(
                    "flex items-center justify-between gap-3 border-b border-hair py-1.5 font-mono text-[0.75rem] transition-colors duration-500 last:border-b-0",
                    entry.id === highlightId && "bg-offwhite/10",
                  )}
                >
                  <span className="flex min-w-0 items-center gap-1.5">
                    <span className="shrink-0 text-muted">{entry.action}</span>
                    <span className="truncate text-paper">{entry.target}</span>
                  </span>
                  <span
                    className={
                      "shrink-0 rounded-full px-2 py-0.5 text-[0.625rem] " +
                      (entry.granted
                        ? "bg-grant-subtle text-grant"
                        : "border border-deny/40 bg-deny-subtle text-deny")
                    }
                  >
                    {entry.granted ? "granted" : "denied"}
                  </span>
                </motion.li>
              ))}
            </AnimatePresence>
          </ol>

          {log.length === 0 && (
            <p className="font-mono text-[0.75rem] text-muted">
              Waiting for the first attempt…
            </p>
          )}

          <p className="sr-only" role="status" aria-live="polite" aria-atomic="true">
            {latest
              ? `${latest.action} ${latest.target}: ${latest.granted ? "granted" : "denied"}.`
              : ""}
          </p>
        </div>
      </div>
    </div>
  );
}
