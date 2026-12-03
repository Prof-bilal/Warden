"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Download, Tag } from "lucide-react";
import { formatCount } from "@/lib/stats";

type Stats = { downloads: number | null };

const GITHUB_URL = "https://github.com/Prof-bilal/Warden";
const NPM_URL = "https://www.npmjs.com/package/warden-sandbox-cli";

const item =
  "inline-flex items-center gap-1.5 text-[0.8125rem] text-muted transition-colors hover:text-ink";

export default function TrustStrip() {
  const [stats, setStats] = useState<Stats>({ downloads: null });

  useEffect(() => {
    let cancelled = false;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 8000);

    fetch("/api/stats", { signal: controller.signal })
      .then((res) => {
        if (!res.ok) return;
        return res.json() as Promise<Stats>;
      })
      .then((data) => {
        if (cancelled || !data) return;
        const downloads =
          typeof data.downloads === "number" && data.downloads >= 0
            ? data.downloads
            : null;
        if (downloads !== null) setStats({ downloads });
      })
      .catch(() => {
        // Keep the static labels when the stats route is unavailable.
      })
      .finally(() => clearTimeout(timer));

    return () => {
      cancelled = true;
      controller.abort();
      clearTimeout(timer);
    };
  }, []);

  const downloadsLabel =
    stats.downloads !== null ? formatCount(stats.downloads) : null;

  return (
    <aside className="home-trust" aria-label="Project facts and adoption">
      <ul>
        <li>
          <a className={item} href={GITHUB_URL} target="_blank" rel="noopener noreferrer">
            Open source · MIT
          </a>
        </li>
        <li>
          <Link className={item} href="/docs/security">
            Runs locally
          </Link>
        </li>
        <li>
          <Link className={item} href="/testing">
            3 OS backends
          </Link>
        </li>
        <li>
          <Link className={item} href="/docs/compatibility">
            18 MCP servers tested
          </Link>
        </li>
        <li>
          <a className={item} href={NPM_URL} target="_blank" rel="noopener noreferrer">
            <Download size={13} aria-hidden="true" />
            {downloadsLabel !== null ? `${downloadsLabel} downloads` : "npm"}
          </a>
        </li>
        <li>
          <Link className={item} href="/docs/install">
            <Tag size={13} aria-hidden="true" />
            v0.2.0-beta.12
          </Link>
        </li>
      </ul>
    </aside>
  );
}
