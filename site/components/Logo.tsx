// macflock mark: a center node with six peers around it.
export function LogoMark({ size = 26 }: { size?: number }) {
  const pts = [0, 60, 120, 180, 240, 300].map((a) => ({
    x: 16 + 9.5 * Math.cos(((a - 90) * Math.PI) / 180),
    y: 16 + 9.5 * Math.sin(((a - 90) * Math.PI) / 180),
  }));
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" fill="none" aria-hidden>
      {pts.map((p, i) => (
        <circle key={i} cx={p.x} cy={p.y} r="3.6" stroke="#2a2733" strokeWidth="1.5" />
      ))}
      <circle cx="16" cy="16" r="4.4" fill="#ff6a2b" />
    </svg>
  );
}

export function Logo() {
  return (
    <span className="logo">
      <LogoMark />
      <span className="logo-word">macflock</span>
    </span>
  );
}
