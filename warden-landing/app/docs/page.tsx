import type { Metadata } from "next";
import { SITE_URL } from "@/lib/seo";
import JsonLd from "@/components/JsonLd";
import { breadcrumbSchema } from "@/lib/schema";
import Link from "next/link";
import PageShell from "@/components/PageShell";
import DocsSidebar from "@/components/DocsSidebar";
import CodeBlock from "@/components/CodeBlock";

export const metadata: Metadata = {
  title: { absolute: "Warden documentation" },
  description:
    "Learn how to run local tools and MCP servers with explicit file, network, environment, and resource permissions.",
  alternates: { canonical: `${SITE_URL}/docs` },
  openGraph: {
    title: "Warden documentation",
    description:
      "Learn how to run local tools and MCP servers with explicit file, network, environment, and resource permissions.",
    url: `${SITE_URL}/docs`,
    images: [{ url: "/og-image.png", width: 1200, height: 630, alt: "Warden documentation" }],
  },
  twitter: {
    card: "summary_large_image",
    title: "Warden documentation",
    description:
      "Learn how to run local tools and MCP servers with explicit file, network, environment, and resource permissions.",
    images: [`${SITE_URL}/og-image.png`],
  },
};

const GROUPS = [
  {
    title: "Run something",
    hint: "A first protected process",
    cards: [
      {
        title: "Autopilot quickstart",
        body: "Approve an offline Linux task. No YAML.",
        href: "/docs/autopilot",
      },
      {
        title: "Filesystem, no policy",
        body: "Start the reviewed MCP server with one read-only folder.",
        href: "/docs/zero-config",
      },
      {
        title: "Manual policy quickstart",
        body: "Write five fields and see a denied read.",
        href: "/docs/quickstart",
      },
    ],
  },
  {
    title: "Extend the boundary",
    hint: "Policies, clients and agents",
    cards: [
      {
        title: "Write a policy",
        body: "Grant files, hosts and variables one field at a time.",
        href: "/docs/write-policy",
      },
      {
        title: "Connect an MCP client",
        body: "Preview and undo a launcher change for your host.",
        href: "/docs/ecosystem-setup",
      },
      {
        title: "Protect an AI agent",
        body: "Let it edit a sanitized copy with secrets hidden.",
        href: "/docs/agent-workspace",
      },
    ],
  },
  {
    title: "Look it up",
    hint: "Reference and limits",
    cards: [
      {
        title: "CLI reference",
        body: "Every command, flag and exit code.",
        href: "/docs/cli",
      },
      {
        title: "Policy schema",
        body: "Every field and where it is enforced.",
        href: "/docs/schema",
      },
      {
        title: "Security and limits",
        body: "What the sandbox does and does not cover.",
        href: "/docs/security",
      },
    ],
  },
];

const QUICK_LINKS = [
  ["/docs/install", "Install"],
  ["/docs/compatibility", "Server compatibility"],
  ["/docs/testing-platforms", "Platform support"],
  ["/docs/faq", "Troubleshooting"],
  ["/docs/proof", "Test evidence"],
] as const;

function Sidebar({ mobile = false }: { mobile?: boolean }) {
  return mobile ? (
    <details className="border border-hair bg-cell p-4 lg:hidden">
      <summary className="cursor-pointer list-none font-mono text-[12px] uppercase tracking-micro text-paper">
        Browse documentation
      </summary>
      <div className="mt-5">
        <DocsSidebar />
      </div>
    </details>
  ) : (
    <DocsSidebar />
  );
}

export default function Docs() {
  return (
    <PageShell>
      <JsonLd
        data={breadcrumbSchema([
          { name: "Home", url: `${SITE_URL}/` },
          { name: "Docs", url: `${SITE_URL}/docs` },
        ])}
      />
      <div className="px-6 pb-20 pt-8 md:pt-12">
        <nav
          className="mb-6 flex items-center gap-2 font-mono text-[10.5px] uppercase tracking-micro text-muted"
          aria-label="Breadcrumb"
        >
          <Link href="/" className="transition-colors hover:text-offwhite">
            Warden
          </Link>
          <span className="text-muted">/</span>
          <span className="text-paper">Docs</span>
        </nav>

        <div className="mb-8 lg:hidden">
          <Sidebar mobile />
        </div>

        <div className="flex gap-12">
          <aside className="hidden w-56 shrink-0 lg:block">
            <div className="sticky top-24">
              <Sidebar />
            </div>
          </aside>

          <article className="min-w-0 flex-1">
            <h1 className="accent-heading font-mono text-[1.9rem] font-semibold leading-[1.1] tracking-[-0.02em] text-offwhite sm:text-[2.4rem]">
              Get from install to a protected run.
            </h1>
            <p className="mt-5 max-w-[42rem] font-sans text-[15px] leading-[1.75] text-muted">
              Every guide opens with a one-minute overview, then keeps the exact
              flags and limits below it. Start with the short path here, or jump
              to the task you already have.
            </p>

            <section
              aria-labelledby="first-run-title"
              className="mt-8 border border-hair bg-cell"
            >
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-hair px-4 py-2.5">
                <span
                  id="first-run-title"
                  className="font-mono text-[10px] uppercase tracking-micro text-acid"
                >
                  Start here · 60 seconds
                </span>
                <span className="font-mono text-[9px] uppercase tracking-micro text-muted">
                  Install · check · pick a path
                </span>
              </div>

              <div className="grid gap-6 p-5 lg:grid-cols-[1fr_1.05fr]">
                <ol className="min-w-0 space-y-3">
                  {[
                    ["Install the beta CLI", "One global npm package."],
                    ["Run warden doctor", "Fix the dependency it names, if any."],
                    ["Pick your first path", "A launcher, Autopilot, or a manual policy."],
                  ].map(([title, body], index) => (
                    <li key={title} className="flex gap-3">
                      <span
                        className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center border border-hair font-mono text-[10px] text-acid"
                        aria-hidden="true"
                      >
                        {index + 1}
                      </span>
                      <span className="min-w-0">
                        <span className="block text-[13.5px] font-medium text-offwhite">
                          {title}
                        </span>
                        <span className="block text-[12.5px] leading-5 text-muted">
                          {body}
                        </span>
                      </span>
                    </li>
                  ))}
                </ol>

                <div className="min-w-0">
                  <CodeBlock>
                    {[
                      "npm i -g warden-sandbox-cli@beta",
                      "warden doctor",
                    ].join("\n")}
                  </CodeBlock>
                  <p className="mt-3 text-[12px] leading-5 text-muted">
                    Linux needs <code>bwrap</code> and <code>strace</code>. Warden
                    refuses to run rather than start without a sandbox.
                  </p>
                </div>
              </div>

              <div className="flex flex-wrap gap-x-5 gap-y-2 border-t border-hair px-5 py-3.5 text-[13px]">
                <Link href="/docs/zero-config" className="text-blueprint">
                  Reviewed Filesystem →
                </Link>
                <Link href="/docs/autopilot" className="text-blueprint">
                  Autopilot →
                </Link>
                <Link href="/docs/quickstart" className="text-blueprint">
                  Manual policy →
                </Link>
              </div>
            </section>

            {GROUPS.map((group) => (
              <section key={group.title} className="mt-10">
                <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-hair pb-2.5">
                  <h2 className="font-mono text-[10px] font-medium uppercase tracking-micro text-offwhite">
                    {group.title}
                  </h2>
                  <span className="font-mono text-[9px] uppercase tracking-micro text-muted">
                    {group.hint}
                  </span>
                </div>
                <div className="mt-4 grid gap-px border border-hair bg-hair md:grid-cols-3">
                  {group.cards.map((card) => (
                    <Link
                      key={card.title}
                      href={card.href}
                      className="group bg-cell p-5 transition-colors hover:bg-offwhite/[0.03]"
                    >
                      <h3 className="font-mono text-[14px] font-semibold text-offwhite">
                        {card.title}
                        <span
                          className="ml-2 inline-block text-acid transition-transform group-hover:translate-x-0.5"
                          aria-hidden="true"
                        >
                          →
                        </span>
                      </h3>
                      <p className="mt-2 font-sans text-[12.5px] leading-[1.65] text-muted">
                        {card.body}
                      </p>
                    </Link>
                  ))}
                </div>
              </section>
            ))}

            <div className="mt-8 flex flex-wrap gap-x-5 gap-y-2 border-t border-hair pt-4 text-[13px]">
              {QUICK_LINKS.map(([href, label]) => (
                <Link key={href} href={href} className="text-blueprint">
                  {label} →
                </Link>
              ))}
            </div>
          </article>
        </div>
      </div>
    </PageShell>
  );
}
