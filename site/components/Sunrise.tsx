import { CopyCommand } from "./CopyCommand";

// Closing call to action with a sun rising behind it. The rays are original
// geometry, not Sol's swirl.
export function Sunrise() {
  // Angles from left horizon (-180) to right horizon (0), skipping the ends.
  const rays = Array.from({ length: 19 }, (_, i) => -171 + i * 9);
  return (
    <section className="sunrise">
      <div className="container sunrise-copy">
        <h2 className="h2 h2-center">Every idle Mac<br />is already a <em>cluster</em>.</h2>
        <p className="lede lede-center">Free and open source. No account, nothing to sign up for.</p>
        <CopyCommand center />
      </div>
      <div className="sun" aria-hidden>
        <div className="sun-glow" />
        <svg className="sun-rays" viewBox="-500 -500 1000 520" preserveAspectRatio="xMidYMax meet">
          {rays.map((a) => {
            const r = (a * Math.PI) / 180;
            const r1 = 255, r2 = Math.abs(a) % 18 === 9 ? 330 : 395;
            return (
              <line key={a} x1={r1 * Math.cos(r)} y1={r1 * Math.sin(r)} x2={r2 * Math.cos(r)} y2={r2 * Math.sin(r)}
                stroke="#fff" strokeOpacity=".62" strokeWidth="11" strokeLinecap="round" />
            );
          })}
          <circle cx="0" cy="0" r="210" fill="none" stroke="#fff" strokeOpacity=".6" strokeWidth="11" />
        </svg>
      </div>
    </section>
  );
}
