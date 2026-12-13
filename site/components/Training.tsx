import { GITHUB_URL } from "./site";

function Bars() {
  const rows = [
    { label: "Close to the pool's answers", a: 0.917, b: 0.93, fmt: (v: number) => v.toFixed(3), min: 0.88, max: 0.94 },
    { label: "Words per answer (pool: 16.4)", a: 19.2, b: 16.3, fmt: (v: number) => v.toFixed(1), min: 0, max: 22 },
  ];
  return (
    <div className="card lora-card reveal">
      <div className="lora-head">
        <b>The pool&rsquo;s cheat sheet, learned by a 3x smaller model</b>
        <span>LoRA on one MacBook Air · 18 minutes · 150 commands it never saw</span>
      </div>
      {rows.map((r) => (
        <div className="lora-row" key={r.label}>
          <div className="lora-label">{r.label}</div>
          {[["Qwen 0.5B", r.a, "base"], ["Fine-tuned", r.b, "tuned"]].map(([n, v, k]) => (
            <div className="lora-bar" key={n as string}>
              <span className="lora-n">{n}</span>
              <span className="lora-track"><i className={k as string} style={{ width: `${((Number(v) - r.min) / (r.max - r.min)) * 100}%` }} /></span>
              <span className="lora-v">{r.fmt(Number(v))}</span>
            </div>
          ))}
        </div>
      ))}
      <div className="lora-foot">Closer to the pool on <b>88 of 150</b> commands, and it learned to answer as briefly.</div>
    </div>
  );
}

function Terminal() {
  const lines = [
    ["find files bigger than 1 GB in Downloads", "find ~/Downloads -size +1G"],
    ["compress my Desktop folder into a zip", "zip -r Desktop.zip ~/Desktop"],
    ["stop my Mac from sleeping for an hour", "caffeinate -t 3600"],
  ];
  return (
    <div className="term reveal">
      <div className="term-bar"><i /><i /><i /><span>examples/shell</span></div>
      <div className="term-body">
        {lines.map(([q, a]) => (
          <div key={q} className="term-pair">
            <div className="term-q"><span>›</span> {q}</div>
            <div className="term-a">{a}</div>
          </div>
        ))}
      </div>
      <div className="term-cap">
        What the Terminal assistant is trained to do: a 7B coder model on the pool writes
        task and command pairs from your man pages, and a 0.5B model learns them.
      </div>
    </div>
  );
}

export function Training() {
  return (
    <section className="training" id="training">
      <div className="container training-grid">
        <div className="training-copy">
          <p className="eyebrow-o">Training</p>
          <h2 className="h2 reveal">The pool writes the data.<br />A smaller model <em>learns</em> it.</h2>
          <p className="lede reveal">
            One training run doesn&rsquo;t split well across Wi-Fi: every step has to wait for
            every Mac. Writing training data does: thousands of independent prompts, spread across
            every idle Mac. Then one Mac fine-tunes a smaller model with LoRA on MLX.
          </p>
          <a className="pill pill-ghost training-link reveal" href={`${GITHUB_URL}/tree/main/examples`}>See the experiments</a>
        </div>
        <div className="training-visual">
          <Bars />
          <Terminal />
        </div>
      </div>
    </section>
  );
}
