"use client";
import { useState } from "react";
import { Check, Copy } from "./icons";
import { GITHUB_URL } from "./site";

const STEPS = [
  {
    t: "Install on every Mac",
    d: "Ollama runs the models. macflock pulls the work.",
    cmd: `brew install ollama && ollama pull nomic-embed-text\nuv tool install git+${GITHUB_URL}`,
  },
  {
    t: "Start a pool on one Mac",
    d: "Postgres holds the queue. Pick any token you like.",
    cmd: `git clone ${GITHUB_URL} && cd macflock\ndocker compose up -d\nMACFLOCK_TOKEN=<token> macflock server`,
  },
  {
    t: "Join every Mac",
    d: "Runs in the background and starts on login.",
    cmd: `macflock join http://<pool-mac>:8000 <token> --daemon`,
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
          Macs on different networks? Put them on the same <a href="https://tailscale.com">Tailscale</a> network and use the pool Mac&rsquo;s Tailscale name. Nothing else changes.
        </p>
      </div>
    </section>
  );
}
