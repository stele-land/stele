"use client";

import { useEffect, useRef, useState } from "react";

const EXAMPLE_URL = "https://x.com/harbor_council/status/1867204415820392448";
const EXAMPLE_POST = "We will keep the night ferry running all winter. No cuts.";

type Line = { at: number; who: string; text: string; tone?: "ok" | "bad" | "dim" };

const LINES: Line[] = [
  { at: 300, who: "stele", text: "capture requested, window opens" },
  { at: 900, who: "witness-1", text: "fetched 200, text normalized" },
  { at: 1300, who: "witness-1", text: "signed", tone: "ok" },
  { at: 1700, who: "witness-2", text: "fetched 200, text normalized" },
  { at: 2100, who: "witness-2", text: "signed", tone: "ok" },
  { at: 2400, who: "witness-3", text: "403 from the site, no signature", tone: "bad" },
  { at: 2800, who: "witness-4", text: "fetched 200, text normalized" },
  { at: 3200, who: "witness-4", text: "signed", tone: "ok" },
  { at: 3500, who: "realm", text: "3 of 5 signatures match, receipt carved", tone: "ok" },
  { at: 3900, who: "witness-5", text: "answered after the quorum, not needed", tone: "dim" },
  { at: 5600, who: "witness-2", text: "re-check: post not found", tone: "bad" },
  { at: 6000, who: "realm", text: "status changed to deleted, added to the feed" },
];
const CERTIFIED = 3500;
const DELETED = 5600;
const END = 6400;

async function sha256(text: string): Promise<string> {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(d), (b) => b.toString(16).padStart(2, "0")).join("");
}

function stamp(base: Date, ms: number): string {
  return new Date(base.getTime() + ms).toISOString().slice(11, 23);
}

function windowStart(d: Date): string {
  return new Date(Math.floor(d.getTime() / 300000) * 300000).toISOString().slice(11, 16);
}

export function Console() {
  const [target, setTarget] = useState(EXAMPLE_URL);
  const [run, setRun] = useState(0);
  const [t, setT] = useState(0);
  const [hash, setHash] = useState("");
  const [base] = useState(() => new Date());
  const [seen, setSeen] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const io = new IntersectionObserver(([e]) => {
      if (e.isIntersecting) {
        setSeen(true);
        io.disconnect();
      }
    }, { threshold: 0.35 });
    io.observe(el);
    return () => io.disconnect();
  }, []);

  useEffect(() => {
    const shared = new URLSearchParams(window.location.search).get("url");
    if (shared && /^https?:\/\//.test(shared)) setTarget(shared);
    const onCapture = (e: Event) => {
      setTarget((e as CustomEvent<string>).detail);
      setRun((r) => r + 1);
    };
    window.addEventListener("stele:capture", onCapture);
    return () => window.removeEventListener("stele:capture", onCapture);
  }, []);

  useEffect(() => {
    const isExample = target === EXAMPLE_URL;
    sha256(isExample ? EXAMPLE_POST : target).then(setHash);
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setT(END);
      return;
    }
    setT(0);
    if (!seen) return;
    const t0 = performance.now();
    let raf = 0;
    const tick = () => {
      const e = performance.now() - t0;
      setT(e);
      if (e < END) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [target, run, seen]);

  const isExample = target === EXAMPLE_URL;
  const certified = t >= CERTIFIED;
  const stop = isExample ? END : DELETED;
  const deleted = isExample && t >= DELETED;
  const signed = LINES.filter((l) => l.text === "signed" && t >= l.at).length;
  const host = (() => {
    try {
      return new URL(target).host;
    } catch {
      return target;
    }
  })();

  return (
    <>
      <div className="console" ref={box} aria-label="Capture console, simulated">
        <div className="console-bar">
          <span className="console-dots" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span className="console-path">stele / captures / {host}</span>
          <span className="console-sim">Simulation</span>
        </div>

        <div className="console-body">
          <section className="pane source" aria-label="The source on the web">
            <p className="pane-label">On the web</p>
            <div className="post" data-deleted={deleted}>
              <p className="post-who">{isExample ? "@harbor_council" : host}</p>
              {isExample ? (
                <p className="post-text">{EXAMPLE_POST}</p>
              ) : (
                <p className="post-text post-url">{target}</p>
              )}
              <p className="post-gone">
                {isExample ? "This post was deleted by the post author." : "This page no longer exists."}
              </p>
            </div>
            <p className="pane-foot">{deleted ? "Two days later" : "Right now"}</p>
          </section>

          <section className="pane log" aria-label="Witness log">
            <p className="pane-label">Witness log</p>
            <ol>
              {LINES.filter((l) => t >= l.at && l.at < stop).map((l, i) => (
                <li key={i} data-tone={l.tone}>
                  <time>{stamp(base, l.at)}</time>
                  <span className="who">{l.who}</span>
                  <span>{l.text}</span>
                </li>
              ))}
              {t < stop && <li className="cursor" aria-hidden="true" />}
            </ol>
          </section>
        </div>

        <dl className="receipt">
          <div>
            <dt>Status</dt>
            <dd>
              <span className="dot" data-state={deleted ? "deleted" : certified ? "ok" : "wait"} />
              {deleted ? "Deleted, still on record" : certified ? "Certified" : "Collecting signatures"}
            </dd>
          </div>
          <div>
            <dt>Witnesses</dt>
            <dd>
              <span className="marks" aria-hidden="true">
                {[0, 1, 2, 3, 4].map((i) => (
                  <i key={i} data-on={i < signed} />
                ))}
              </span>
              {signed} of 5
            </dd>
          </div>
          <div>
            <dt>{isExample ? "Text hash" : "Hash of your link"}</dt>
            <dd className="mono">{hash ? `${hash.slice(0, 8)}…${hash.slice(-4)}` : "…"}</dd>
          </div>
          <div>
            <dt>Window</dt>
            <dd className="mono">{windowStart(base)} UTC</dd>
          </div>
        </dl>
      </div>
      <p className="console-caption">
        {isExample
          ? "Example: the account and the post are made up."
          : "Simulated with your link: no witness fetched it and nothing was written."}{" "}
        <button className="replay" type="button" onClick={() => setRun((r) => r + 1)}>
          Replay
        </button>
      </p>
    </>
  );
}
