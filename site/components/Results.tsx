const STATS = [
  { big: "2.5x", what: "embeddings", from: "52 to 130 items a second", how: "6,000 texts, nomic-embed-text" },
  { big: "2.8x", what: "text generation", from: "3m34s down to 1m16s", how: "300 prompts, Qwen 2.5 1.5B" },
  { big: "16%", what: "faster on MLX", from: "36.1s on Ollama, 31.1s on MLX", how: "same model, same 200 prompts" },
  { big: "9m51s", what: "1,551 commands explained", from: "15m49s on one Mac", how: "the man page cheat sheet in the repo" },
];

export function Results() {
  return (
    <section className="results" id="results">
      <div className="container">
        <p className="eyebrow-o">Results</p>
        <h2 className="h2 h2-wide reveal">Measured on <em>two</em> MacBook Airs.</h2>
        <p className="lede results-lede reveal">
          An M3 and an M5 with 16 GB each, on home Wi-Fi. One Mac first, then both, on the same
          workload. The commands are in the repo, so you can run them on your own Macs.
        </p>
        <div className="stats">
          {STATS.map((s, i) => (
            <div className="stat card reveal" key={s.what} style={{ transitionDelay: `${i * 70}ms` }}>
              <div className="stat-big">{s.big}</div>
              <div className="stat-what">{s.what}</div>
              <div className="stat-from">{s.from}</div>
              <div className="stat-how">{s.how}</div>
            </div>
          ))}
        </div>
        <p className="results-note reveal">
          Single runs, two unequal Macs. The faster one took 56 to 71% of every job without any
          tuning, because each Mac pulls work at its own pace.
        </p>
      </div>
    </section>
  );
}
