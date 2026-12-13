"use client";
import { useState } from "react";
import { Check, Copy } from "./icons";
import { GITHUB_URL, INSTALL_CMD } from "./site";

const MODES = [
  {
    id: "app",
    label: "Menu bar app",
    cmd: INSTALL_CMD,
    note: "The menu bar app and the macflock command. Apple Silicon, macOS 13 or later.",
  },
  {
    id: "cli",
    label: "Command line only",
    cmd: `${INSTALL_CMD} -s -- --cli-only`,
    note: "Just the macflock command, for headless Macs and Intel Macs.",
  },
] as const;

// The closing call to action: what "Install macflock" scrolls to. One command
// in a card, one big button that copies it, and the sunrise behind.
export function Install() {
  const [mode, setMode] = useState<(typeof MODES)[number]["id"]>("app");
  const [copied, setCopied] = useState(false);
  const m = MODES.find((x) => x.id === mode)!;
  const rays = Array.from({ length: 19 }, (_, i) => -171 + i * 9);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(m.cmd);
      setCopied(true);
      setTimeout(() => setCopied(false), 2200);
    } catch { /* clipboard refused; the command stays selectable */ }
  };

  return (
    <section className="install" id="install">
      <div className="container install-grid">
        <div className="install-copy reveal">
          <h2 className="h2">Every idle Mac<br />is already a <em>cluster</em>.</h2>
          <p className="lede">Free and open source. One command, no account, nothing to sign up for.</p>
          <ul className="install-facts">
            <li><Check size={12} /> No sudo, and every download is checked against the release</li>
            <li><Check size={12} /> Updates the same way: run it again</li>
            <li><Check size={12} /> Remove it all with <code>--uninstall</code></li>
          </ul>
        </div>

        <div className="install-card reveal">
          <div className="install-tabs" role="tablist">
            {MODES.map((x) => (
              <button key={x.id} role="tab" aria-selected={mode === x.id}
                className={mode === x.id ? "on" : ""} onClick={() => { setMode(x.id); setCopied(false); }}>
                {x.label}
              </button>
            ))}
          </div>
          <div className="install-code">
            <span className="cmd-dollar">$</span>
            <code>{m.cmd}</code>
          </div>
          <button className={`install-copy-btn${copied ? " done" : ""}`} onClick={copy}>
            {copied ? <><Check size={15} /> Copied. Paste it into Terminal.</> : <><Copy size={15} /> Copy command</>}
          </button>
          <p className="install-note">{m.note} <a href={`${GITHUB_URL}#install`}>Read the install notes</a></p>
        </div>
      </div>

      <div className="sun" aria-hidden>
        <div className="sun-glow" />
        <svg className="sun-rays" viewBox="-500 -500 1000 520" preserveAspectRatio="xMidYMax meet">
          {rays.map((a) => {
            const r = (a * Math.PI) / 180;
            const r1 = 255, r2 = Math.abs(a) % 18 === 9 ? 330 : 395;
            return (
              <line key={a} x1={r1 * Math.cos(r)} y1={r1 * Math.sin(r)} x2={r2 * Math.cos(r)} y2={r2 * Math.sin(r)}
                stroke="#fff" strokeOpacity=".62" strokeWidth="11" strokeLinecap="round" />
            );
          })}
          <circle cx="0" cy="0" r="210" fill="none" stroke="#fff" strokeOpacity=".6" strokeWidth="11" />
        </svg>
      </div>
    </section>
  );
}
