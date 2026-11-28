import Link from "next/link";
import EcosystemShell from "@/components/EcosystemShell";
import SetupWizard from "@/components/SetupWizard";
import { createMetadata } from "@/lib/seo";
export const metadata = createMetadata({
  title: "Set up Warden for your AI client",
  description:
    "Choose your MCP host, review a policy profile, and generate reversible local setup commands.",
  path: "/setup",
});
export default async function Page({
  searchParams,
}: {
  searchParams: Promise<{ pack?: string; client?: string }>;
}) {
  const { pack, client } = await searchParams;
  return (
    <EcosystemShell
      active="/setup"
      eyebrow="MCP client setup"
      title="Your agent. Your tools. Your boundaries."
      description="Choose a client and review a server policy. The wizard generates commands to preview, apply, or undo a local MCP wrapper."
    >
      <nav aria-label="Other ways to start" className="mb-6 flex flex-wrap gap-x-5 gap-y-2 text-sm text-blueprint underline underline-offset-4">
        <Link href="/docs/zero-config">Run the Filesystem MCP server on Linux</Link>
        <Link href="/docs/quickstart">Sandbox a local command</Link>
        <Link href="/docs/autopilot">Try offline Autopilot on Linux</Link>
      </nav>
      <SetupWizard initialClient={client} initialPack={pack} />
    </EcosystemShell>
  );
}
