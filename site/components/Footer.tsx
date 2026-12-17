import { Logo } from "./Logo";
import { GITHUB_URL, PAPER_URL, X_URL } from "./site";

export function Footer() {
  return (
    <footer className="footer">
      <div className="container footer-grid">
        <div>
          <Logo />
          <p className="foot-tag">Your idle Macs, put to work.</p>
          <p className="foot-small">
            Inspired by Apple&rsquo;s <a href={PAPER_URL}>Minions paper</a>.
          </p>
          <p className="foot-small">© 2026 macflock · MIT licensed</p>
        </div>
        <div className="foot-cols">
          <div>
            <p className="foot-h">Project</p>
            <a href={GITHUB_URL}>GitHub</a>
            <a href={`${GITHUB_URL}#readme`}>Documentation</a>
            <a href={PAPER_URL}>The Minions paper</a>
          </div>
          <div>
            <p className="foot-h">Follow the build</p>
            <a href={X_URL}>X</a>
            <a href={`${GITHUB_URL}/releases`}>Releases</a>
          </div>
        </div>
      </div>
    </footer>
  );
}
