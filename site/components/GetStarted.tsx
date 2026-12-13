"use client";
import { useState } from "react";
import { Check, Copy } from "./icons";

const STEPS = [
  {
    t: "Install on every Mac",
    d: "The menu bar app and the macflock command. Ollama or MLX runs the models.",
    cmd: `curl -fsSL https://raw.githubusercontent.com/asrithtanniru/macflock/main/install.sh | sh\nbrew install ollama && ollama pull nomic-embed-text`,
  },
  {
    t: "Start a pool on one Mac",
    d: "Click Start a pool in the menu bar. Or from Terminal:",
    cmd: `macflock server`,
  },
  {
    t: "Join the others",
    d: "Paste the pool's token into the menu. Or from Terminal:",
    cmd: `macflock join <token>`,
  },
];

function CopyBlock({ text }: { text: string }) {
  const [ok, setOk] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setOk(true);
      setTimeout(() => setOk(false), 1600);
    } catch { /* clipboard refused; text stays selectable */ }
  };
  return (
    <div className="code">
      <pre>{text.split("\n").map((l, i) => <div key={i}><span className="cmd-dollar">$</span>{l}</div>)}</pre>
      <button className="code-copy" onClick={copy} aria-label="Copy commands">
        {ok ? <Check size={13} /> : <Copy size={14} />}
      </button>
    </div>
  );
}

export function GetStarted() {
  return (
    <section className="start" id="start">
      <div className="container">
        <p className="eyebrow-o">Get started</p>
        <h2 className="h2">Three steps.<br />Then the flock <em>takes it</em> from there.</h2>
        <div className="steps">
          {STEPS.map((s, i) => (
            <div className="step card reveal" key={s.t} style={{ transitionDelay: `${i * 80}ms` }}>
              <div className="step-n">{i + 1}</div>
              <h3>{s.t}</h3>
              <p>{s.d}</p>
              <CopyBlock text={s.cmd} />
            </div>
          ))}
        </div>
        <p className="start-note">
          Macs on the same Wi-Fi find the pool by themselves. On different networks? Put them on <a href="https://tailscale.com">Tailscale</a> and join with the pool Mac&rsquo;s Tailscale name.
        </p>
      </div>
    </section>
  );
}
