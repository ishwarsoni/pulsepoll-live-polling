import { useEffect, useRef, useState } from "react";
import { shareUrl } from "../api";

/** Share-link field with a copy button and brief "Copied" feedback. */
export default function CopyLink({ slug, compact = false }: { slug: string; compact?: boolean }) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  const url = shareUrl(slug);

  useEffect(() => () => window.clearTimeout(timer.current), []);

  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
    } catch {
      // Clipboard API can be unavailable (e.g. non-secure origin); fall back
      // to selecting the text so the user can copy it manually.
      const input = document.getElementById(`share-${slug}`) as HTMLInputElement | null;
      input?.select();
      document.execCommand?.("copy");
    }
    setCopied(true);
    timer.current = window.setTimeout(() => setCopied(false), 2000);
  }

  if (compact) {
    return (
      <button type="button" className="btn btn-ghost btn-small" onClick={copy}>
        {copied ? "Copied ✓" : "Copy link"}
      </button>
    );
  }
  return (
    <div className="copy-link">
      <input id={`share-${slug}`} readOnly value={url} onFocus={(e) => e.target.select()} />
      <button type="button" className="btn btn-primary" onClick={copy}>
        {copied ? "Copied ✓" : "Copy link"}
      </button>
    </div>
  );
}
