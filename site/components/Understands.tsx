import { Check } from "./icons";

function Battery() {
  return (
    <div className="mini">
      <div className="mini-row"><span className="dot dot-working" />Power adapter<span className="chip chip-idle">Eligible</span></div>
      <div className="mini-row"><span className="dot dot-standby" />Battery 42%<span className="chip chip-standby">Waits</span></div>
      <div className="mini-row"><span className="dot dot-standby" />Low Power Mode<span className="chip chip-standby">Waits</span></div>
    </div>
  );
}

function Thermal() {
  return (
    <div className="mini">
      <div className="mini-label">CPU speed limit</div>
      <svg viewBox="0 0 220 90" className="mini-chart">
        <line x1="0" y1="34" x2="220" y2="34" stroke="#ff6a2b" strokeDasharray="4 4" strokeWidth="1.2" />
        <text x="2" y="48" fontSize="9" fill="#ff6a2b">backs off at 80%</text>
        <rect x="104" y="6" width="46" height="64" fill="#ff6a2b" fillOpacity=".09" rx="5" />
        <path d="M0 14 C30 14 60 15 80 22 S100 56 118 58 S140 40 152 22 S190 14 220 14" fill="none" stroke="#2a2733" strokeWidth="1.8" />
        <text x="127" y="82" textAnchor="middle" fontSize="9" fill="#8b8896">work paused</text>
      </svg>
    </div>
  );
}

function Memory() {
  return (
    <div className="mini">
      <div className="mini-label">Free unified memory <b>9.8 GB</b></div>
      <div className="mem-bar"><i style={{ width: "61%" }} /></div>
      <div className="mem-models">
        <span className="chip chip-idle"><Check size={10} /> nomic-embed 0.6</span>
        <span className="chip chip-idle"><Check size={10} /> qwen2.5:7b 4.7</span>
        <span className="chip chip-standby">qwen2.5:14b 9.0</span>
      </div>
    </div>
  );
}

function Heal() {
  const ev = [
    ["12:41", "m3-air claimed #27", ""],
    ["12:42", "Lid closed", "warn"],
    ["12:43", "Lease expired, requeued", ""],
    ["12:43", "m5-air finished #27", "ok"],
  ];
  return (
    <div className="mini">
      {ev.map(([t, e, k], i) => (
        <div className="tl" key={i}>
          <span className="tl-t">{t}</span>
          <span className={`tl-dot ${k}`} />
          <span className={`tl-e ${k}`}>{e}</span>
        </div>
      ))}
    </div>
  );
}

const CARDS = [
  { ui: <Battery />, c: "On the charger by default. Battery, idle time, heat and memory are all settings, per Mac or for the whole pool." },
  { ui: <Thermal />, c: "Fanless Air getting warm? It backs off before you would ever notice." },
  { ui: <Memory />, c: "Loads a model only when the memory is actually free. Your tabs stay yours." },
  { ui: <Heal />, c: "Close the lid mid job. A 90 second lease hands the work to the next Mac." },
];

export function Understands() {
  return (
    <section className="understands">
      <div className="container">
        <h2 className="h2 h2-wide reveal">
          macflock understands your Macs,
          <br />
          not just your queue.
        </h2>
        <div className="u-grid">
          {CARDS.map((x, i) => (
            <figure className="u-card reveal" key={i} style={{ transitionDelay: `${i * 70}ms` }}>
              <div className="u-stage">{x.ui}</div>
              <figcaption>{x.c}</figcaption>
            </figure>
          ))}
        </div>
      </div>
    </section>
  );
}
