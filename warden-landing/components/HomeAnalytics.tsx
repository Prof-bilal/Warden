"use client";

import { useEffect } from "react";

type Gtag = (
  command: "event",
  name: string,
  params?: Record<string, unknown>,
) => void;

declare global {
  interface Window {
    dataLayer?: unknown[];
    gtag?: Gtag;
  }
}

// GA4 events for the landing page. Sent through the existing gtag loader; the
// dataLayer push is a fallback for when the tag has not initialized yet.
function send(name: string, params: Record<string, unknown> = {}) {
  if (typeof window.gtag === "function") {
    window.gtag("event", name, params);
    return;
  }
  window.dataLayer = window.dataLayer || [];
  window.dataLayer.push({ event: name, ...params });
}

export default function HomeAnalytics() {
  useEffect(() => {
    let proofSeen = false;
    let copySeen = false;

    function onClick(event: MouseEvent) {
      const target = event.target as HTMLElement | null;
      if (!target) return;

      const link = target.closest<HTMLAnchorElement>("a[data-analytics]");
      if (link) {
        const name = link.dataset.analytics;
        if (name === "hero-install") {
          send("hero_install_click", {
            link_url: link.getAttribute("href") ?? "",
          });
        } else if (name === "hero-github") {
          send("hero_github_click", {
            link_url: link.getAttribute("href") ?? "",
          });
        }
        return;
      }

      const copy = target.closest<HTMLButtonElement>(
        'button[aria-label="Copy code"], button[aria-label="Copy command"]',
      );
      if (copy && !copySeen) {
        copySeen = true;
        const source = copy.closest("[id^='proof-panel']")
          ? "proof"
          : copy.closest(".home-hero")
            ? "hero"
            : "other";
        send("first_code_copy", {
          elapsed_ms: Math.round(performance.now()),
          source,
        });
      }
    }

    document.addEventListener("click", onClick, true);

    const proof = document.getElementById("proof");
    let observer: IntersectionObserver | undefined;
    if (proof && "IntersectionObserver" in window) {
      observer = new IntersectionObserver(
        (entries) => {
          if (proofSeen || !entries.some((entry) => entry.isIntersecting)) return;
          proofSeen = true;
          send("proof_block_view");
          observer?.disconnect();
        },
        { threshold: 0.4 },
      );
      observer.observe(proof);
    }

    return () => {
      document.removeEventListener("click", onClick, true);
      observer?.disconnect();
    };
  }, []);

  return null;
}
