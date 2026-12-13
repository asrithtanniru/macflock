import { DawnArc } from "./DawnArc";
import { Check, Chevron, Folder } from "./icons";
import { GITHUB_URL, PAPER_URL } from "./site";

function Working({ label = "Flock is working" }: { label?: string }) {
  return <span className="status status-working"><span className="spin" />{label}</span>;
}

function QueueCard() {
  const rows = [
    {
      t: "Embed research-papers.jsonl",
      d: "10,000 chunks with nomic-embed-text, split across three Macs. 27 of 40 subtasks done.",
      s: <Working />, p: 68,
    },
    {
      t: "Classify support-tickets.jsonl",
      d: "2,400 tickets on Llama 3.2 3B. The M3 stepped aside when you opened the lid.",
      s: <Working />, p: 41,
    },
    {
      t: "Summarize meeting-notes.jsonl",
      d: "180 notes summarized overnight while the office was empty.",
      s: <span className="status status-done"><Check /> Done</span>,
    },
    {
      t: "Synthetic Q&A for the eval set",
      d: "5,000 pairs, waiting for the next idle window.",
      s: <span className="status status-queued">Queued</span>,
    },
  ];
  return (
    <div className="card queue-card">
      <div className="qc-head"><Folder color="#ff8a4c" /> Tonight&rsquo;s queue</div>
      {rows.map((r) => (
        <div className="qc-row" key={r.t}>
          <div className="qc-main">
            <div className="qc-title">{r.t}</div>
            <div className="qc-desc">{r.d}</div>
            {r.p !== undefined && (
              <div className="qc-bar"><i style={{ width: `${r.p}%` }} /></div>
            )}
          </div>
          <div className="qc-status">{r.s}</div>
        </div>
      ))}
      <div className="qc-group"><Folder color="#f2b84b" /> Nightly re-index <span>3</span></div>
    </div>
  );
}

function FlockCard() {
  const macs = [
    { n: "m5-air", c: "Apple M5 · 16 GB", s: "Working", k: "working" },
    { n: "m3-air", c: "Apple M3 · 16 GB", s: "Standing by", k: "standby" },
    { n: "studio-mbp", c: "M2 Pro · 32 GB", s: "Idle", k: "idle" },
  ];
  return (
    <div className="card flock-card">
      <div className="fc-head">Your flock</div>
      {macs.map((m) => (
        <div className="fc-row" key={m.n}>
          <span className={`dot dot-${m.k}`} />
          <div className="fc-name">{m.n}<small>{m.c}</small></div>
          <span className={`chip chip-${m.k}`}>{m.s}</span>
        </div>
      ))}
      <div className="fc-foot"><span>Free right now</span><b>31.4 of 64 GB</b></div>
    </div>
  );
}

export function Hero() {
  return (
    <section className="hero" id="top">
      <div className="container hero-grid">
        <div className="hero-copy">
          <a className="badge" href={PAPER_URL}>
            Inspired by Apple&rsquo;s Minions paper. Read it
            <Chevron size={13} />
          </a>
          <h1 className="h1">
            Your idle Macs,
            <br />
            put to work.
          </h1>
          <p className="lede">
            macflock turns the Macs you already own into one batch inference queue.
            Every idle Mac pulls a slice of the job, on Ollama or Apple&rsquo;s MLX,
            and nothing runs while you&rsquo;re using it. It lives in your menu bar.
          </p>
          <div className="cta-row">
            <a className="pill pill-orange pill-lg" href="#install">Install macflock</a>
            <a className="pill pill-ghost pill-lg" href={GITHUB_URL}>View on GitHub</a>
          </div>
        </div>
        <div className="hero-visual">
          <DawnArc />
          <QueueCard />
          <FlockCard />
        </div>
      </div>
    </section>
  );
}
