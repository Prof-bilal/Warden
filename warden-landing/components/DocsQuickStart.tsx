import Link from "next/link";
import CodeBlock from "@/components/CodeBlock";
import { docsQuickStart } from "@/lib/docs-quick";

export default function DocsQuickStart({ slug }: { slug: string }) {
  const quick = docsQuickStart[slug];
  if (!quick) return null;

  return (
    <section
      aria-label="One-minute overview"
      className="mt-8 border border-hair bg-cell"
    >
      <div className="flex items-center justify-between gap-3 border-b border-hair px-4 py-2.5">
        <span className="font-mono text-[10px] uppercase tracking-micro text-acid">
          In one minute
        </span>
        <span className="font-mono text-[9px] uppercase tracking-micro text-muted">
          Summary · full detail below
        </span>
      </div>

      <div className="p-4 sm:p-5">
        <p className="text-sm leading-6 text-paper">{quick.summary}</p>

        <ol className="mt-4 space-y-2">
          {quick.steps.map((step, index) => (
            <li
              key={step}
              className="flex gap-3 text-[13.5px] leading-6 text-muted"
            >
              <span
                className="mt-1 flex h-4 w-4 shrink-0 items-center justify-center border border-hair font-mono text-[9px] text-acid"
                aria-hidden="true"
              >
                {index + 1}
              </span>
              <span>{step}</span>
            </li>
          ))}
        </ol>

        {quick.command && (
          <CodeBlock className="mt-4">{quick.command}</CodeBlock>
        )}

        {quick.caveat && (
          <p className="mt-3 text-[12px] leading-5 text-muted">
            <span className="font-mono text-[9.5px] uppercase tracking-micro text-offwhite">
              Keep in mind{" "}
            </span>
            {quick.caveat}
          </p>
        )}

        {quick.next && (
          <Link
            href={quick.next.href}
            className="mt-3 inline-block text-[13px] text-blueprint underline underline-offset-4"
          >
            {quick.next.label} →
          </Link>
        )}
      </div>
    </section>
  );
}
