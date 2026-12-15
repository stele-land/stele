"use client";

import { useState } from "react";

type Kind = "deleted" | "modified" | "account";

type Entry = {
  kind: Kind;
  source: string;
  where: string;
  captured: string;
  changed: string;
  witnesses: number;
  before: string;
  after?: string;
};

const ENTRIES: Entry[] = [
  {
    kind: "deleted",
    source: "@harbor_council",
    where: "X",
    captured: "12 Dec, 09:05",
    changed: "14 Dec, 22:41",
    witnesses: 3,
    before: "We will keep the night ferry running all winter. No cuts.",
  },
  {
    kind: "modified",
    source: "northwind-energy.com/pledge",
    where: "Web page",
    captured: "3 Nov, 14:20",
    changed: "9 Dec, 06:02",
    witnesses: 5,
    before: "We will be carbon neutral by 2030.",
    after: "We are working toward lower emissions.",
  },
  {
    kind: "account",
    source: "@metro_transit_ops",
    where: "X",
    captured: "30 Nov, 11:12",
    changed: "8 Dec, 19:30",
    witnesses: 4,
    before: "Line 4 will reopen on Monday. The tunnel inspection found no damage.",
  },
  {
    kind: "deleted",
    source: "@lakeside_mayor",
    where: "X",
    captured: "28 Oct, 18:45",
    changed: "29 Oct, 07:10",
    witnesses: 4,
    before: "The tap water is safe to drink.",
  },
];

const LABEL: Record<Kind, string> = {
  deleted: "Deleted",
  modified: "Rewritten",
  account: "Account gone",
};

const FILTERS: { id: Kind | "all"; label: string }[] = [
  { id: "all", label: "All" },
  { id: "deleted", label: "Deleted" },
  { id: "modified", label: "Rewritten" },
  { id: "account", label: "Account gone" },
];

export function Feed() {
  const [filter, setFilter] = useState<Kind | "all">("all");
  const rows = ENTRIES.filter((e) => filter === "all" || e.kind === filter);

  return (
    <div className="feed">
      <div className="feed-bar">
        <div className="feed-tabs" role="tablist" aria-label="Filter the feed">
          {FILTERS.map((f) => (
            <button
              key={f.id}
              role="tab"
              aria-selected={filter === f.id}
              onClick={() => setFilter(f.id)}
              type="button"
            >
              {f.label}
            </button>
          ))}
        </div>
        <span className="feed-count">{rows.length} receipts</span>
      </div>
      <ul className="feed-list">
        {rows.map((e) => (
          <li key={e.source + e.captured}>
            <div className="feed-meta">
              <span className="feed-kind" data-kind={e.kind}>
                {LABEL[e.kind]}
              </span>
              <span className="feed-source">
                {e.source}
                <span>{e.where}</span>
              </span>
              <span className="feed-time">
                said {e.captured} · {e.kind === "modified" ? "changed" : "gone"} {e.changed}
              </span>
            </div>
            {e.after ? (
              <div className="feed-diff">
                <p className="del">
                  <span aria-hidden="true">−</span>
                  <s>{e.before}</s>
                </p>
                <p className="add">
                  <span aria-hidden="true">+</span>
                  {e.after}
                </p>
              </div>
            ) : (
              <p className="feed-quote">
                <s>{e.before}</s>
              </p>
            )}
            <div className="feed-proof">
              <span className="marks" aria-hidden="true">
                {[0, 1, 2, 3, 4].map((i) => (
                  <i key={i} data-on={i < e.witnesses} />
                ))}
              </span>
              {e.witnesses} of 5 witnesses
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
