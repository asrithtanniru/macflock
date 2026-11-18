// Small stroke icons. No emoji anywhere on the site.
type P = { size?: number; className?: string };
const base = (size = 16) => ({
  width: size, height: size, viewBox: "0 0 24 24", fill: "none",
  stroke: "currentColor", strokeWidth: 1.7, strokeLinecap: "round" as const,
  strokeLinejoin: "round" as const,
});

export const Chevron = ({ size = 14, className }: P) => (
  <svg {...base(size)} className={className}><path d="m9 6 6 6-6 6" /></svg>
);
export const Check = ({ size = 12, className }: P) => (
  <svg {...base(size)} strokeWidth={2.4} className={className}><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>
);
export const Copy = ({ size = 15, className }: P) => (
  <svg {...base(size)} className={className}>
    <rect x="9" y="9" width="11" height="11" rx="2.5" /><path d="M5 15V6.5A2.5 2.5 0 0 1 7.5 4H15" />
  </svg>
);
export const GitHub = ({ size = 16, className }: P) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" className={className}>
    <path d="M12 2a10 10 0 0 0-3.16 19.49c.5.09.68-.22.68-.48v-1.7c-2.78.6-3.37-1.34-3.37-1.34-.45-1.16-1.11-1.47-1.11-1.47-.91-.62.07-.6.07-.6 1 .07 1.53 1.03 1.53 1.03.9 1.52 2.34 1.08 2.91.83.09-.65.35-1.09.63-1.34-2.22-.25-4.55-1.11-4.55-4.94 0-1.09.39-1.98 1.03-2.68-.1-.25-.45-1.27.1-2.65 0 0 .84-.27 2.75 1.02a9.56 9.56 0 0 1 5 0c1.91-1.29 2.75-1.02 2.75-1.02.55 1.38.2 2.4.1 2.65.64.7 1.03 1.59 1.03 2.68 0 3.84-2.34 4.68-4.57 4.93.36.31.68.92.68 1.85v2.74c0 .27.18.58.69.48A10 10 0 0 0 12 2Z" />
  </svg>
);
export const Plus = ({ size = 16, className }: P) => (
  <svg {...base(size)} className={className}><path d="M12 5v14M5 12h14" /></svg>
);
export const Folder = ({ color, size = 18 }: { color: string; size?: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24">
    <path d="M3 7.2A2.2 2.2 0 0 1 5.2 5h4.1l2 2.2h7.5A2.2 2.2 0 0 1 21 9.4v8.4a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8Z" fill={color} />
    <path d="M3 10h18v7.8a2.2 2.2 0 0 1-2.2 2.2H5.2A2.2 2.2 0 0 1 3 17.8Z" fill="#fff" fillOpacity=".28" />
  </svg>
);

// Section marks: simple filled glyphs in the brand orange.
export const MarkJoin = () => (
  <svg width="34" height="34" viewBox="0 0 34 34" fill="none">
    <circle cx="17" cy="17" r="5" fill="#ff6a2b" />
    {[0, 60, 120, 180, 240, 300].map((a) => (
      <circle key={a} cx={17 + 11 * Math.cos((a * Math.PI) / 180)} cy={17 + 11 * Math.sin((a * Math.PI) / 180)} r="3" fill="#ff6a2b" fillOpacity=".45" />
    ))}
  </svg>
);
export const MarkBatch = () => (
  <svg width="34" height="34" viewBox="0 0 34 34" fill="none">
    <rect x="5" y="6" width="24" height="5" rx="2.5" fill="#ff6a2b" />
    <rect x="5" y="14.5" width="18" height="5" rx="2.5" fill="#ff6a2b" fillOpacity=".7" />
    <rect x="5" y="23" width="11" height="5" rx="2.5" fill="#ff6a2b" fillOpacity=".4" />
  </svg>
);
export const MarkAside = () => (
  <svg width="34" height="34" viewBox="0 0 34 34" fill="none">
    <path d="M17 4a13 13 0 1 0 13 13A10 10 0 0 1 17 4Z" fill="#ff6a2b" />
  </svg>
);
