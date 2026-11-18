// The blurred dawn arc that sits behind floating cards (Sol's signature light).
// Pure CSS: stacked ring gradients, blurred, with the lower half masked away.
export function DawnArc({ className = "" }: { className?: string }) {
  return (
    <div className={`dawn ${className}`} aria-hidden>
      <div className="dawn-ring dawn-outer" />
      <div className="dawn-ring dawn-inner" />
      <div className="dawn-band" />
    </div>
  );
}
