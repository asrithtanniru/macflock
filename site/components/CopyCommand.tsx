"use client";
import { useState } from "react";
import { Check, Copy } from "./icons";
import { GITHUB_URL, JOIN_CMD } from "./site";

// Sol pairs a grey email pill with an orange pill button. Ours: the join command.
export function CopyCommand({ center = false }: { center?: boolean }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(JOIN_CMD);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch { /* clipboard refused; the text is still selectable */ }
  };
  return (
    <div className={`cmd-row${center ? " cmd-center" : ""}`}>
      <button className="cmd" onClick={copy} aria-label="Copy the join command">
        <span className="cmd-text"><span className="cmd-dollar">$</span>{JOIN_CMD}</span>
        <span className="cmd-copy">{copied ? <Check size={13} /> : <Copy size={14} />}</span>
      </button>
      <a className="pill pill-orange" href={GITHUB_URL}>Get it on GitHub</a>
    </div>
  );
}
