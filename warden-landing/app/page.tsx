import type { Metadata } from "next";
import Link from "next/link";
import { SITE_URL } from "@/lib/seo";
import Hero from "@/components/Hero";
import BoundaryExample from "@/components/BoundaryExample";
import RunAnywhere from "@/components/RunAnywhere";
import JsonLd from "@/components/JsonLd";
import ProblemLedger from "@/components/ProblemLedger";
import ProofTabs from "@/components/ProofTabs";
import TrustStrip from "@/components/bp/TrustStrip";
import HomeAnalytics from "@/components/HomeAnalytics";

import "./home.css";

const description =
  "A local, open-source sandbox for MCP servers and coding agents. Grant only the files, hosts, and secrets a tool needs. Deny by default.";

export const metadata: Metadata = {
  title: { absolute: "Warden Sandbox CLI for MCP Servers & AI Agents" },
  description,
  alternates: {
    canonical: SITE_URL,
  },
  openGraph: {
    title: "Warden Sandbox CLI for MCP Servers & AI Agents",
    description,
    url: SITE_URL,
    images: [
      {
        url: `${SITE_URL}/og-image.png`,
        width: 1200,
        height: 630,
        alt: "Warden Sandbox CLI for MCP Servers & AI Agents",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: "Warden Sandbox CLI for MCP Servers & AI Agents",
    description,
    images: [`${SITE_URL}/og-image.png`],
  },
};

const workflows = [
  {
    title: "Run a reviewed MCP server",
    body: "On Linux, launch the bundled Filesystem server with read-only access to one directory you choose.",
    href: "/docs/zero-config",
    link: "Run the Filesystem quickstart",
    recommended: true,
  },
  {
    title: "Review a package before installing",
    body: "Block a release that is too new, or whose install hooks you have not reviewed. Default cooldown: 48 hours.",
    href: "/docs/install-guard",
    link: "Open the Install Guard guide",
    recommended: false,
  },
  {
    title: "Sandbox a local tool",
    body: "Write a policy for the files, hosts, and environment variables a command needs.",
    href: "/docs/quickstart",
    link: "Run a tool with a policy",
    recommended: false,
  },
];

export default function Home() {
  const softwareSchema = {
    "@context": "https://schema.org",
    "@type": "SoftwareApplication",
    name: "Warden",
    applicationCategory: "DeveloperApplication",
    operatingSystem: ["Linux", "macOS", "Windows"],
    description:
      "An open-source permission layer for local AI tools, MCP servers, and other local processes, using OS-native sandboxing with explicit permissions.",
    "@id": `${SITE_URL}/#software`,
    url: SITE_URL,
    isAccessibleForFree: true,
    downloadUrl: "https://github.com/Prof-bilal/Warden/releases",
    installUrl: "https://www.npmjs.com/package/warden-sandbox-cli",
    license: "https://opensource.org/licenses/MIT",
    offers: {
      "@type": "Offer",
      price: "0",
      priceCurrency: "USD",
    },
    author: {
      "@type": "Person",
      name: "Abdullah Bilal",
      alternateName: "Prof-bilal",
      url: "https://github.com/Prof-bilal",
    },
    keywords: "MCP, sandbox, security, AI tooling, Model Context Protocol",
    softwareVersion: "0.2.0-beta.12",
    screenshot: `${SITE_URL}/og-image.png`,
  };

  return (
    <main id="main-content" className="home home-shell">
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(softwareSchema) }}
      />
      <JsonLd
        data={{
          "@context": "https://schema.org",
          "@type": "WebPage",
          "@id": `${SITE_URL}/#webpage`,
          url: SITE_URL,
          name: "Warden Sandbox CLI for MCP Servers & AI Agents",
          description,
          isPartOf: { "@type": "WebSite", name: "Warden", url: SITE_URL },
          mainEntity: { "@id": `${SITE_URL}/#software` },
        }}
      />

      <Hero />
      <TrustStrip />

      <section id="problem" className="home-section" aria-labelledby="problem-title">
        <h2 id="problem-title" className="accent-heading">The default is full trust.</h2>
        <p className="home-intro">
          An MCP server is a process, not a plugin. Install one and it inherits
          the shell that launched it.
        </p>
        <ProblemLedger />
        <div className="home-actions">
          <Link href="/docs/quickstart">
            Walk through your first policy <span aria-hidden="true">→</span>
          </Link>
          <Link href="/v2">What’s new in the 2.0 preview <span aria-hidden="true">→</span></Link>
        </div>
      </section>

      <section id="start" className="home-section" aria-labelledby="start-title">
        <h2 id="start-title" className="accent-heading">What you can do</h2>
        <p className="home-intro">
          Start with one reviewed path. Each keeps its first policy small enough to
          read, and links to the full guide.
        </p>
        <div className="home-grid home-workflows">
          {workflows.map(({ title, body, href, link, recommended }) => (
            <article key={href}>
              {recommended && <p className="home-meta mb-2">Recommended</p>}
              <h3>{title}</h3>
              <p className="mt-2">{body}</p>
              <Link className="home-section-link" href={href}>
                {link} <span aria-hidden="true">→</span>
              </Link>
            </article>
          ))}
        </div>
        <p className="mt-4 text-sm text-muted">
          Also: <Link href="/docs/agent-workspace" className="underline underline-offset-4 hover:text-ink">keep credentials out of the agent workspace</Link>{" "}
          or <Link href="/docs/autopilot" className="underline underline-offset-4 hover:text-ink">try Autopilot on Linux</Link>.
        </p>
      </section>

      <BoundaryExample />

      <section id="proof" className="home-section" aria-labelledby="proof-title">
        <h2 id="proof-title" className="accent-heading">Don’t trust the claim. Read the log.</h2>
        <p className="home-intro">
          One policy goes in, and every allow and deny comes out as a JSONL
          record. The policy and audit tabs show that format; Test result shows
          the recorded Linux run. Coverage varies by backend, so the known gaps
          are documented too.{" "}
          <code>warden doctor --prove</code> runs the check on your own machine.
        </p>
        <ProofTabs />
        <div className="home-actions">
          <Link href="/testing">Browse the full run <span aria-hidden="true">→</span></Link>
          <Link href="/docs/security">Read the security model <span aria-hidden="true">→</span></Link>
        </div>

        <RunAnywhere />
      </section>

      <section id="how-to-use" className="home-section" aria-labelledby="how-to-use-title">
        <h2 id="how-to-use-title" className="accent-heading">
          One command. One policy. A smaller blast radius.
        </h2>
        <p className="home-intro">
          Install Warden, choose your client, and give your first tool only the
          access it needs. The sandbox refuses to run if it cannot enforce the policy.
        </p>
        <div className="home-actions">
          <Link href="/docs/install" className="site-cta home-cta">
            Install Warden <span aria-hidden="true">→</span>
          </Link>
          <Link href="/setup">
            Find your setup guide <span aria-hidden="true">→</span>
          </Link>
        </div>
      </section>

      <HomeAnalytics />
    </main>
  );
}
