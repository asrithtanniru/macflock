import { LogoMark } from "./Logo";
import { Check } from "./icons";

// App-window mock for the sticky feature column. `active` highlights the pane
// the text on the left is talking about.
export function PoolWindow({ active }: { active: number }) {
  const macs = [
    { n: "m5-air", s: "Working", k: "working", free: 9.8, ram: 16 },
    { n: "m3-air", s: active === 2 ? "Stepped aside" : "Standing by", k: "standby", free: 4.2, ram: 16 },
    { n: "rohans-mbp", s: "Idle", k: "idle", free: 17.4, ram: 32 },
  ];
  const jobs = [
    { k: "embed", m: "nomic-embed-text", f: "research-papers.jsonl", d: 27, t: 40 },
    { k: "complete", m: "llama3.2:3b", f: "support-tickets.jsonl", d: 9, t: 22 },
    { k: "complete", m: "qwen2.5:7b", f: "meeting-notes.jsonl", d: 23, t: 23 },
  ];
  const models = [
    ["nomic-embed-text", "0.6 GB", true], ["llama3.2:3b", "2.0 GB", true],
    ["qwen2.5:7b", "4.7 GB", true], ["llama3.1:8b", "4.9 GB", true], ["qwen2.5:14b", "9.0 GB", true],
    ["llama3.3:70b", "43 GB", false],
  ] as const;

  return (
    <div className="window">
      <aside className="win-side">
        <div className="win-brand"><LogoMark size={20} /> macflock</div>
        {["Overview", "Jobs", "Macs", "Models", "Settings"].map((x, i) => (
          <div key={x} className={`win-nav${i === 0 ? " on" : ""}`}>{x}</div>
        ))}
        <div className="win-user"><span className="avatar">HP</span><div>Home pool<small>3 Macs joined</small></div></div>
      </aside>
      <div className="win-main">
        <div className="win-greet">Good evening</div>
        <div className="win-sub">3 Macs online · 31.4 GB free of 64 GB pooled · 41,180 items tonight</div>

        <div className={`win-macs pane${active === 0 ? " pane-on" : ""}`}>
          {macs.map((m) => (
            <div className="wm" key={m.n}>
              <div className="wm-top"><span className={`dot dot-${m.k}`} /><b>{m.n}</b><span className={`chip chip-${m.k}`} data-chip={m.n}>{m.s}</span></div>
              <div className="wm-bar"><i style={{ width: `${(m.free / m.ram) * 100}%` }} /></div>
              <div className="wm-meta">{m.free} GB free of {m.ram}</div>
            </div>
          ))}
        </div>

        <div className="win-cols">
          <div className={`win-jobs pane${active === 1 ? " pane-on" : ""}`}>
            <div className="win-tabs"><span className="on">Running</span><span>Queued</span><span>Done</span></div>
            {jobs.map((j) => (
              <div className="wj" key={j.f}>
                <div className="wj-top">
                  <span className={`kind kind-${j.k}`}>{j.k}</span>
                  <b>{j.f}</b>
                  <span className={`wj-count${j.d === j.t ? " ok" : ""}`}>
                    {j.d === j.t ? <><Check size={11} /> done</> : `${j.d}/${j.t}`}
                  </span>
                </div>
                <div className="wj-model">{j.m}</div>
                <div className="qc-bar"><i style={{ width: `${(j.d / j.t) * 100}%` }} className={j.d === j.t ? "full" : ""} /></div>
              </div>
            ))}
          </div>
          <div className="win-models">
            <div className="wmod-h">Runs on this pool</div>
            {models.map(([n, s, ok]) => (
              <div className="wmod" key={n}>
                <span className={ok ? "" : "muted"}>{n}</span>
                <span className={ok ? "fit" : "nofit"}>{ok ? s : "too big"}</span>
              </div>
            ))}
          </div>
        </div>

        <div className={`toast${active === 2 ? " toast-on" : ""}`}>
          <span className="dot dot-standby" />
          <div><b>m3-air stepped aside.</b> You&rsquo;re back, so it finished subtask 27, unloaded the model and returned 4.9 GB.</div>
        </div>
      </div>
    </div>
  );
}
