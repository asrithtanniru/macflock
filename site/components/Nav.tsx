import { Logo } from "./Logo";
import { GitHub } from "./icons";
import { GITHUB_URL } from "./site";

export function Nav() {
  return (
    <header className="nav-wrap">
      <nav className="nav">
        <a href="#top" aria-label="macflock, back to top"><Logo /></a>
        <div className="nav-links">
          <a href="#how">How it works</a>
          <a href="#start">Get started</a>
          <a href="#faq">FAQ</a>
        </div>
        <div className="nav-actions">
          <a className="pill pill-ghost pill-sm" href={GITHUB_URL}><GitHub size={14} /> Star</a>
          <a className="pill pill-orange pill-sm" href={GITHUB_URL}>Get macflock</a>
        </div>
      </nav>
    </header>
  );
}
