// macflock mark: six Macs linked to a core, as in the app icon.
export function LogoMark({ size = 26 }: { size?: number }) {
  const pts = [0, 60, 120, 180, 240, 300].map((a) => ({
    x: 16 + 11 * Math.cos(((a - 90) * Math.PI) / 180),
    y: 16 + 11 * Math.sin(((a - 90) * Math.PI) / 180),
  }));
  return (
    <svg width={size} height={size} viewBox="0 0 32 32" fill="none" aria-hidden>
      {pts.map((p, i) => (
        <line key={`l${i}`} x1="16" y1="16" x2={p.x} y2={p.y} stroke="#2a2733" strokeOpacity=".25" strokeWidth="1" />
      ))}
      {pts.map((p, i) => (
        <rect key={i} x={p.x - 3} y={p.y - 2.2} width="6" height="4.4" rx="1.2" fill="#fff" stroke="#2a2733" strokeWidth="1.4" />
      ))}
      <circle cx="16" cy="16" r="4.3" fill="#ff6a2b" />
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
