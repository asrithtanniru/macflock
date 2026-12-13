import { LogoMark } from "./Logo";

// The menu bar app, as it looks when you click the icon. `active` follows the
// feature text on the left: 0 the Macs, 1 the running job, 2 This Mac's rules.
export function PoolWindow({ active }: { active: number }) {
  const settings = active === 2;
  const macs = [
    { n: "air-m5", me: false, k: "working", free: 9.8, ram: 16, d: "Apple M5 · ollama + mlx · charger · working on qwen2.5:1.5b" },
    { n: "air-m3", me: true, k: "working", free: 6.1, ram: 16, d: "Apple M3 · ollama + mlx · charger · after 3 min idle" },
    { n: "studio-mbp", me: false, k: "standby", free: 17.4, ram: 32, d: "M2 Pro · ollama · standing by: you're using this Mac" },
  ];
  const rules: [string, string, string][] = [
    ["Start after I'm away for", "3 min", "step"],
    ["Only on the charger", "on", "toggle"],
    ["On battery, stop below", "50%", "step dim"],
    ["Keep memory free for me", "6 GB", "step"],
    ["Pause when the Mac runs hot", "on", "toggle"],
  ];

  return (
    <div className="mb">
      <div className="mb-bar">
        <span className="mb-time">Tue 9:41 PM</span>
        <span className="mb-icons">
          <span className="mb-me"><LogoMark size={16} /></span>
          <svg width="15" height="11" viewBox="0 0 15 11"><path d="M7.5 9.6 9.3 7.8a2.5 2.5 0 0 0-3.6 0Zm-3.3-3.3 1 1a3.3 3.3 0 0 1 4.6 0l1-1a4.7 4.7 0 0 0-6.6 0ZM1.6 3.7l1 1a7 7 0 0 1 9.8 0l1-1a8.4 8.4 0 0 0-11.8 0Z" fill="currentColor" /></svg>
          <span className="mb-batt"><i /></span>
        </span>
      </div>

      <div className="mp">
        <div className="mp-head">
          <LogoMark size={18} />
          <span className="mp-word">macflock</span>
          <span className="mp-status">{settings ? "Standing by" : "Working on qwen2.5:1.5b"}</span>
        </div>
        <div className="mp-tabs">
          <span className={settings ? "" : "on"}>Pool</span>
          <span className={settings ? "on" : ""}>This Mac</span>
          <span>Host</span>
        </div>

        {!settings ? (
          <>
            <div className={`mp-macs pane${active === 0 ? " pane-on" : ""}`}>
              {macs.map((m) => (
                <div className="mp-mac" key={m.n}>
                  <div className="mp-mac-top">
                    <span className={`dot dot-${m.k}`} />
                    <b>{m.n}</b>
                    {m.me && <small>this Mac</small>}
                    <span className="mp-free">{m.free} GB free</span>
                  </div>
                  <div className="wm-bar"><i style={{ width: `${(m.free / m.ram) * 100}%` }} /></div>
                  <div className="mp-detail">{m.d}</div>
                </div>
              ))}
            </div>
            <div className={`mp-job pane${active === 1 ? " pane-on" : ""}`}>
              <div className="wj-top">
                <span className="kind kind-complete">complete</span>
                <b>qwen2.5:1.5b</b>
                <span className="wj-count">18/25</span>
              </div>
              <div className="qc-bar"><i style={{ width: "72%" }} /></div>
              <div className="mp-split"><span>air-m5 11</span><span>air-m3 7</span></div>
            </div>
            <div className="mp-row">
              <span>This Mac works when idle</span>
              <span className="mp-toggle on" />
            </div>
          </>
        ) : (
          <div className="mp-rules pane pane-on">
            {rules.map(([t, v, kind]) => (
              <div className={`mp-rule${kind.includes("dim") ? " dim" : ""}`} key={t}>
                <div>
                  <div className="mp-rule-t">{t}</div>
                  <div className="mp-rule-s">Pool default</div>
                </div>
                {kind.startsWith("toggle") ? (
                  <span className={`mp-toggle${v === "on" ? " on" : ""}`} />
                ) : (
                  <span className="mp-step"><i>−</i>{v}<i>+</i></span>
                )}
              </div>
            ))}
            <div className="mp-now">Right now: standing by, you&rsquo;re using this Mac. It starts after 3 min away.</div>
          </div>
        )}

        <div className="mp-foot"><span>Open at login</span><span>Quit</span></div>
      </div>
    </div>
  );
}
