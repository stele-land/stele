"use client";

import { useEffect, useState } from "react";

type Example = { source: string; kind: string; text: string; gone: string; recorded: string };

const EXAMPLES: Example[] = [
  {
    source: "@harbor_council",
    kind: "Post on X",
    text: "We will keep the night ferry running all winter.",
    gone: "Deleted by the author",
    recorded: "12 Dec 2026, 09:05 UTC",
  },
  {
    source: "northwind-energy.com/pledge",
    kind: "Web page",
    text: "We will be carbon neutral by 2030.",
    gone: "Page rewritten, target removed",
    recorded: "3 Nov 2026, 14:20 UTC",
  },
  {
    source: "@lakeside_mayor",
    kind: "Post on X",
    text: "The tap water is safe to drink.",
    gone: "Deleted by the author",
    recorded: "28 Oct 2026, 18:45 UTC",
  },
];

const HOLD = 1400;
const PER_CHAR = 42;
const PAUSE = 500;
const MARK = 260;
const SHOW = 3000;
const FADE = 500;

function timeline(e: Example) {
  const erased = HOLD + e.text.length * PER_CHAR;
  const record = erased + PAUSE;
  const end = record + 5 * MARK + SHOW;
  return { erased, record, end: end + FADE };
}

async function sha256(text: string): Promise<string> {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(d), (b) => b.toString(16).padStart(2, "0")).join("");
}

export function Stage() {
  const [index, setIndex] = useState(0);
  const [t, setT] = useState(0);
  const [still, setStill] = useState(false);
  const [hashes, setHashes] = useState<string[]>([]);

  useEffect(() => {
    Promise.all(EXAMPLES.map((e) => sha256(e.text))).then(setHashes);
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setStill(true);
      return;
    }
    let raf = 0;
    let start = performance.now();
    let i = 0;
    const tick = (now: number) => {
      let e = now - start;
      const end = timeline(EXAMPLES[i]).end;
      if (e >= end) {
        i = (i + 1) % EXAMPLES.length;
        start = now;
        e = 0;
        setIndex(i);
      }
      setT(e);
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, []);

  const ex = EXAMPLES[index];
  const tl = timeline(ex);
  const now = still ? tl.end - FADE : t;
  const removed = Math.max(0, Math.min(ex.text.length, Math.floor((now - HOLD) / PER_CHAR)));
  const kept = ex.text.length - removed;
  const isGone = now >= tl.erased;
  const marks = now < tl.record ? 0 : Math.min(3, Math.floor((now - tl.record) / MARK) + 1);
  const fading = now > tl.end - FADE;
  const hash = hashes[index];

  return (
    <figure className="stage" data-fading={fading} aria-label="Example: a deleted post stays on record">
      <div className="stage-top">
        <span>
          <b>{ex.source}</b>
          <span className="stage-kind">{ex.kind}</span>
        </span>
        <span className="stage-pills">
          <span className="stage-status" data-gone={isGone}>
            <i />
            {isGone ? ex.gone : "Live"}
          </span>
          <span className="stage-gno" data-on={marks >= 3}>
            Carved on gno.land · receipt #{42 + index}
          </span>
        </span>
      </div>

      <blockquote className="stage-text" data-recorded={marks >= 3} aria-label={ex.text}>
        <span className="layer" aria-hidden="true">
          <span className="solid">{ex.text.slice(0, kept)}</span>
          {!isGone && <span className="caret" data-typing={now > HOLD} />}
          <span className="carved">{ex.text.slice(kept)}</span>
        </span>
        <span className="layer chisel" key={`${index}-${marks >= 3}`} aria-hidden="true">
          {ex.text}
        </span>
      </blockquote>

      <figcaption className="stage-record" data-on={marks > 0}>
        <span className="stage-rec">
          <i />
          On record since {ex.recorded}
        </span>
        <span className="stage-marks">
          {[0, 1, 2, 3, 4].map((i) => (
            <i key={i} data-on={i < marks} />
          ))}
          {marks} of 5 witnesses
        </span>
        <span className="stage-hash">sha256 {hash ? `${hash.slice(0, 8)}…${hash.slice(-4)}` : ""}</span>
        <span className="stage-realm">
          carved in <b>gno.land/r/stele</b>
        </span>
      </figcaption>

      <div className="stage-dots" aria-hidden="true">
        {EXAMPLES.map((_, i) => (
          <i key={i} data-on={i === index} />
        ))}
        <span>Examples, made up</span>
      </div>
    </figure>
  );
}
