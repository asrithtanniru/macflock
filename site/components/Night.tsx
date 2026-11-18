const POINTS = [
  ["No cloud.", "Inference runs on Ollama, on machines you own. Nothing is sent anywhere else."],
  ["No open ports.", "Macs pull work over your tailnet. Nothing on any Mac is listening."],
  ["Token gated.", "Only Macs holding your pool token can claim work or read results."],
  ["Open source.", "MIT licensed. Read every line, run your own server, fork it."],
];

export function Night() {
  return (
    <section className="night" id="privacy">
      <div className="container night-grid">
        <div>
          <p className="eyebrow-o">Privacy</p>
          <h2 className="h2 h2-light">Your data<br />never leaves your Macs.</h2>
        </div>
        <div>
          <p className="night-lede">The whole system is a queue, a server you run and the Macs you trust. There is no account and no one else in the loop.</p>
          <div className="night-list">
            {POINTS.map(([a, b]) => (
              <p key={a}><b>{a}</b> {b}</p>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
