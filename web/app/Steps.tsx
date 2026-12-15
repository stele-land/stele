import { Reveal } from "./Reveal";

function Paste() {
  return (
    <svg viewBox="0 0 240 150" aria-hidden="true">
      <rect x="16" y="56" width="208" height="38" rx="19" className="s-frame" />
      <text x="34" y="80" className="s-mono">x.com/harbor_council/…</text>
      <rect x="168" y="62" width="50" height="26" rx="13" className="s-solid" />
      <text x="193" y="79" textAnchor="middle" className="s-btn">Capture</text>
      <path d="M150 104l6 18 4-7 8 0z" className="s-cursor" />
    </svg>
  );
}

function Fetch() {
  const ys = [18, 44, 70, 96, 122];
  return (
    <svg viewBox="0 0 240 150" aria-hidden="true">
      <circle cx="34" cy="75" r="6" className="s-dot-on" />
      {ys.map((y) => (
        <g key={y}>
          <path d={`M40 75C90 75 100 ${y + 8} 140 ${y + 8}`} className="s-wire" pathLength={1} />
          <rect x="140" y={y} width="84" height="16" rx="3" className="s-frame" />
          <rect x="148" y={y + 6} width={y % 52 ? 44 : 56} height="4" rx="2" className="s-bar" />
        </g>
      ))}
    </svg>
  );
}

function Sign() {
  const ys = [18, 44, 70, 96, 122];
  const ok = [true, true, false, true, false];
  return (
    <svg viewBox="0 0 240 150" aria-hidden="true">
      {ys.map((y, i) => (
        <g key={y}>
          <rect x="16" y={y} width="56" height="16" rx="3" className={ok[i] ? "s-frame-on" : "s-frame"} />
          <text x="44" y={y + 11.5} textAnchor="middle" className={ok[i] ? "s-tiny-on" : "s-tiny"}>
            {ok[i] ? "signed" : "—"}
          </text>
          {ok[i] && <path d={`M72 ${y + 8}C120 ${y + 8} 120 75 160 75`} className="s-wire-on" pathLength={1} />}
        </g>
      ))}
      <rect x="160" y="55" width="64" height="40" rx="4" className="s-frame-on" />
      <text x="192" y="72" textAnchor="middle" className="s-tiny-on">gno.land</text>
      <text x="192" y="85" textAnchor="middle" className="s-tiny">3 of 5</text>
    </svg>
  );
}

function Recheck() {
  return (
    <svg viewBox="0 0 240 150" aria-hidden="true">
      <line x1="20" y1="75" x2="220" y2="75" className="s-wire" pathLength={1} />
      <circle cx="44" cy="75" r="6" className="s-dot-on" />
      <circle cx="120" cy="75" r="6" className="s-dot-on" />
      <circle cx="196" cy="75" r="6" className="s-dot-bad" />
      <text x="44" y="56" textAnchor="middle" className="s-tiny">Dec 12</text>
      <text x="120" y="56" textAnchor="middle" className="s-tiny">Dec 13</text>
      <text x="196" y="56" textAnchor="middle" className="s-tiny">Dec 14</text>
      <text x="44" y="102" textAnchor="middle" className="s-tiny-on">live</text>
      <text x="120" y="102" textAnchor="middle" className="s-tiny-on">same</text>
      <text x="196" y="102" textAnchor="middle" className="s-tiny-bad">deleted</text>
    </svg>
  );
}

const STEPS = [
  { art: <Paste />, title: "You paste a link", text: "A page or an X post. Or add a whole account to a watchlist." },
  {
    art: <Fetch />,
    title: "Five witnesses fetch it",
    text: "Each from its own machine, cleaning the text with the same public rules.",
  },
  {
    art: <Sign />,
    title: "Three must sign the same text",
    text: "The Stele realm on gno.land checks each signature, then carves the text hash.",
  },
  {
    art: <Recheck />,
    title: "They come back later",
    text: "If the post disappears or the page changes, the new state joins the feed.",
  },
];

export function Steps() {
  return (
    <Reveal>
      <ol className="steps">
      {STEPS.map((s, i) => (
        <li key={s.title} style={{ "--i": i } as React.CSSProperties}>
          <div className="steps-art">{s.art}</div>
          <p className="steps-n">{i + 1}</p>
          <h3>{s.title}</h3>
          <p>{s.text}</p>
        </li>
      ))}
      </ol>
    </Reveal>
  );
}
