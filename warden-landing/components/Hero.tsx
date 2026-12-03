import Link from "next/link";
import { ArrowRight } from "lucide-react";
import CopyChip from "@/components/bp/CopyChip";
import SandboxVisualizer from "@/components/SandboxVisualizer";

const installCommand = "npm i -g warden-sandbox-cli@beta";

const policy = `command: ["/bin/cat", "./data/notes.txt"]
filesystem:
  read: ["./data"]
  write: []
network:
  allow: []
env:
  allow: []`;

export default function Hero() {
  return (
    <section className="home-hero">
      <div>
        <p className="home-meta">Open source · MIT · runs locally</p>
        <h1>Your AI tools run with all your permissions. Warden gives them less.</h1>
        <p className="home-intro">
          A local, open-source sandbox for MCP servers — the servers that connect
          AI clients to tools and data — and coding agents. Grant only the files,
          hosts, and environment variables a tool needs, and see every decision in
          the audit log. Deny by default. Fail closed.
        </p>
        <div className="home-actions">
          <Link href="/docs/install" className="site-cta home-cta" data-analytics="hero-install">
            Install Warden <ArrowRight size={16} aria-hidden="true" />
          </Link>
          <Link href="#boundary">
            See a blocked request <span aria-hidden="true">↓</span>
          </Link>
          <a
            href="https://github.com/Prof-bilal/Warden"
            data-analytics="hero-github"
          >
            View on GitHub <span aria-hidden="true">↗</span>
          </a>
        </div>
        <CopyChip value={installCommand} className="home-copy" />
      </div>

      <div className="home-hero-demo">
        <SandboxVisualizer compact />
        <details className="home-policy">
          <summary>View the example policy</summary>
          <div className="home-policy-body">
            <pre><code>{policy}</code></pre>
            <p className="home-policy-command">
              <span aria-hidden="true">$ </span>
              <code>warden run --policy ./policy.yaml</code>
            </p>
          </div>
        </details>
      </div>
    </section>
  );
}
