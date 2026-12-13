"use client";
import { useEffect, useRef, useState } from "react";
import { MarkAside, MarkBatch, MarkJoin } from "./icons";
import { PoolWindow } from "./PoolWindow";

const BLOCKS = [
  {
    mark: <MarkJoin />,
    h: <>Join a Mac.<br />The flock <em>finds</em> the work.</>,
    p: "Install with one command and paste the pool's token. Macs on the same Wi-Fi find the pool by themselves, anywhere else over Tailscale. Each Mac pulls its own work, so nothing on it waits for incoming connections.",
  },
  {
    mark: <MarkBatch />,
    h: <>Whatever the batch.<br />The flock gets it <em>done</em>.</>,
    p: "Embeddings for a RAG index, ticket classification, summaries, synthetic eval data. One JSONL in, split into small subtasks, one ordered file out.",
  },
  {
    mark: <MarkAside />,
    h: <>You come back.<br />It <em>steps aside</em>.</>,
    p: "A Mac only works on its owner's terms: away for a few minutes, on the charger, cool, with memory to spare. Every rule is a setting in the menu bar. Touch the trackpad and it finishes its chunk, unloads the model and hands your memory back.",
  },
];

export function Features() {
  const [active, setActive] = useState(0);
  const refs = useRef<(HTMLDivElement | null)[]>([]);

  useEffect(() => {
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => {
          if (e.isIntersecting) setActive(Number((e.target as HTMLElement).dataset.i));
        });
      },
      { rootMargin: "-45% 0px -45% 0px" },
    );
    refs.current.forEach((el) => el && io.observe(el));
    return () => io.disconnect();
  }, []);

  return (
    <section className="features" id="how">
      <div className="container features-grid">
        <div className="features-text">
          {BLOCKS.map((b, i) => (
            <div
              key={i}
              data-i={i}
              ref={(el) => { refs.current[i] = el; }}
              className={`fblock${active === i ? " fblock-on" : ""}`}
            >
              <div className="fmark">{b.mark}</div>
              <h2 className="h2">{b.h}</h2>
              <p className="fp">{b.p}</p>
            </div>
          ))}
        </div>
        <div className="features-visual">
          <div className="sticky-shot">
            <div className="shot-glow" aria-hidden />
            <PoolWindow active={active} />
          </div>
        </div>
      </div>
    </section>
  );
}
