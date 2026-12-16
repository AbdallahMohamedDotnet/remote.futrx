import type { SandboxLink } from "@/modules/daytona/models/daytonaViews.ts";

/** A related project or chat: a link when the viewer can open it, else plain text. */
export function SandboxLinkText({ link }: { link: SandboxLink | null }) {
  if (!link) return <span class="text-ink-400">None</span>;
  return link.href ? (
    <a href={link.href} class="break-words text-accent-blue hover:underline">
      {link.label}
    </a>
  ) : (
    <span class="break-words">{link.label}</span>
  );
}
