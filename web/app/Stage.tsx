"use client";

import { useEffect, useState } from "react";
import { normalized, receipt } from "@/lib/data";
import { sha256Hex } from "@/lib/normalize";
import { REALM_SHORT } from "@/lib/site";

type Example = { id: number; source: string; kind: string; text: string; normalized: string; gone: string; recorded: string };

const GONE: Record<number, string> = {
  42: "Deleted by the author",
  43: "Page rewritten, target removed",
  45: "Deleted by the author",
};

const EXAMPLES: Example[] = [42, 43, 45].map((id) => {
  const r = receipt(id)!;
  const first = r.checks[0];
  const text = first.text ?? "";
  return {
    id,
    source: r.source,
    kind: r.kind === "post" ? "Post on X" : "Web page",
    text,
    normalized: normalized(r, text),
    gone: GONE[id],
    recorded: first.at,
  };
});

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

export function Stage() {
  const [index, setIndex] = useState(0);
  const [t, setT] = useState(0);
  const [still, setStill] = useState(false);
  const [hashes, setHashes] = useState<string[]>([]);

  useEffect(() => {
    Promise.all(EXAMPLES.map((e) => sha256Hex(e.normalized))).then(setHashes);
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
            Carved on gno.land · receipt #{ex.id}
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
          carved in <b>{REALM_SHORT}</b>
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
