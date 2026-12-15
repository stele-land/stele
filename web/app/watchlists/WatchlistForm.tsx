"use client";

import { useState } from "react";
import { PARAMS } from "@/lib/site";

function targetProblem(line: string): string | null {
  try {
    const u = new URL(line);
    if (u.protocol !== "https:" && u.protocol !== "http:") return "must start with https://";
    if ((u.host === "x.com" || u.host === "twitter.com") && u.pathname.split("/").filter(Boolean).length !== 1) {
      return "for X, add the account (https://x.com/name), not a single post";
    }
    return null;
  } catch {
    return "is not a link";
  }
}

export function WatchlistForm() {
  const [name, setName] = useState("");
  const [targets, setTargets] = useState("");
  const [every, setEvery] = useState(60);
  const [pot, setPot] = useState("10");
  const [errors, setErrors] = useState<string[]>([]);
  const [call, setCall] = useState<string | null>(null);

  function submit(e: React.FormEvent) {
    e.preventDefault();
    const lines = targets
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean);
    const problems: string[] = [];
    if (!name.trim()) problems.push("Give the list a name.");
    if (lines.length === 0) problems.push("Add at least one page or X account.");
    lines.forEach((l, i) => {
      const p = targetProblem(l);
      if (p) problems.push(`Line ${i + 1} ${p}.`);
    });
    if (every < PARAMS.minEveryMinutes || every % 5 !== 0) problems.push("Check at least every 60 minutes, in steps of 5.");
    const gnot = Number(pot);
    if (!(gnot > 0)) problems.push("Put some GNOT in the pot so witnesses can be paid.");
    setErrors(problems);
    if (problems.length) {
      setCall(null);
      return;
    }
    const ugnot = Math.round(gnot * 1_000_000);
    setCall(
      `CreateWatchlist(${JSON.stringify(name.trim())}, ${JSON.stringify(lines.join("\n"))}, ${every})\nFund(<new list id>)  -send ${ugnot}ugnot`,
    );
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <label>
        <span>Name</span>
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Terms of service of the apps I use" />
      </label>
      <label>
        <span>Pages and X accounts, one per line</span>
        <textarea
          rows={4}
          value={targets}
          onChange={(e) => setTargets(e.target.value)}
          placeholder={"https://example.com/terms\nhttps://x.com/some_account"}
          spellCheck={false}
        />
        <small>For an X account, witnesses capture each new post and check it again later.</small>
      </label>
      <div className="form-row">
        <label>
          <span>Check every</span>
          <select value={every} onChange={(e) => setEvery(Number(e.target.value))}>
            <option value={60}>hour</option>
            <option value={360}>6 hours</option>
            <option value={720}>12 hours</option>
            <option value={1440}>day</option>
          </select>
        </label>
        <label>
          <span>Pot, in GNOT</span>
          <input inputMode="decimal" value={pot} onChange={(e) => setPot(e.target.value)} />
        </label>
      </div>
      {errors.length > 0 && (
        <ul className="form-errors" role="alert">
          {errors.map((er) => (
            <li key={er}>{er}</li>
          ))}
        </ul>
      )}
      <button className="btn" type="submit">
        Create with Adena
      </button>
      {call && (
        <div className="call" role="status">
          <p>
            <b>Simulation.</b> Nothing was sent. Once the realm is live, Adena will ask you to sign these two calls:
          </p>
          <pre className="mono">{call}</pre>
        </div>
      )}
    </form>
  );
}
