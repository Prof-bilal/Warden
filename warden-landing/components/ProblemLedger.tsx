import Link from "next/link";
import type { LucideIcon } from "lucide-react";
import { Folder, Gauge, Globe, KeyRound } from "lucide-react";
import WardenMark from "@/components/bp/WardenMark";

type Scope = {
  icon: LucideIcon;
  name: string;
  value: string;
  note: string;
};

const inherited: Scope[] = [
  { icon: Folder, name: "Filesystem", value: "/", note: "every readable path" },
  { icon: Globe, name: "Network", value: "*", note: "every reachable host" },
  { icon: KeyRound, name: "Environment", value: "all", note: "every exported secret" },
  { icon: Gauge, name: "Runtime", value: "none", note: "no memory or time limit" },
];

const scoped: Scope[] = [
  {
    icon: Folder,
    name: "Filesystem",
    value: "./project · ./output",
    note: "read · write",
  },
  {
    icon: Globe,
    name: "Network",
    value: "api.github.com",
    note: "one host",
  },
  {
    icon: KeyRound,
    name: "Environment",
    value: "GITHUB_TOKEN",
    note: "one variable",
  },
  {
    icon: Gauge,
    name: "Runtime",
    value: "512 MB · 300 s",
    note: "memory · timeout",
  },
];

function ScopeRows({ rows }: { rows: Scope[] }) {
  return (
    <ul className="problem-scopes">
      {rows.map(({ icon: Icon, name, value, note }) => (
        <li key={name} className="problem-scope-row">
          <Icon size={13} aria-hidden />
          <span className="problem-scope-name">{name}</span>
          <div className="problem-scope-access">
            <code className="problem-scope-value">{value}</code>
            <span className="problem-leader" aria-hidden="true" />
            <span className="problem-scope-note">{note}</span>
          </div>
        </li>
      ))}
    </ul>
  );
}

export default function ProblemLedger() {
  return (
    <div className="problem-ledger">
      <div className="problem-state problem-state--inherited">
        <div className="problem-state-head">
          <span className="problem-step">01</span>
          <h3 className="problem-state-name">Without a policy</h3>
          <span className="problem-tag problem-tag--open">Inherited</span>
        </div>
        <div className="problem-command">
          <span className="problem-prompt" aria-hidden="true">
            $
          </span>
          <code>npx -y @modelcontextprotocol/server-filesystem ~/code</code>
        </div>
        <ScopeRows rows={inherited} />
      </div>

      <div className="problem-gate">
        <span className="problem-gate-mark">
          <WardenMark size={14} />
        </span>
        <code>warden run --policy ./policy.yaml -- &lt;command&gt;</code>
        <span className="problem-gate-note">deny by default</span>
      </div>

      <div className="problem-state problem-state--scoped">
        <div className="problem-state-head">
          <span className="problem-step">02</span>
          <h3 className="problem-state-name">With that policy</h3>
          <span className="problem-tag problem-tag--scoped">Enforced</span>
        </div>
        <ScopeRows rows={scoped} />
      </div>

      <p className="problem-ledger-note">
        Everything not listed in the policy is denied. If the sandbox cannot
        start, the tool does not run.{" "}
        <Link href="/docs/security">How it is enforced</Link>.
      </p>
    </div>
  );
}
