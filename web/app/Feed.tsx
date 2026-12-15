"use client";

import { useState } from "react";
import type { FeedItem } from "@/lib/data";

type Kind = FeedItem["kind"];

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

export function Feed({ items }: { items: FeedItem[] }) {
  const [filter, setFilter] = useState<Kind | "all">("all");
  const rows = items.filter((e) => filter === "all" || e.kind === filter);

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
          <li key={e.id}>
            <a className="feed-row" href={`/receipts/${e.id}`}>
              <div className="feed-meta">
                <span className="feed-kind" data-kind={e.kind}>
                  {LABEL[e.kind]}
                </span>
                <span className="feed-source">
                  {e.source}
                  <span>{e.where}</span>
                </span>
                <span className="feed-time">
                  said {e.said} · {e.kind === "modified" ? "changed" : "gone"} {e.changed}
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
                {e.witnesses} of 5
                <span className="feed-go" aria-hidden="true">
                  →
                </span>
              </div>
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}
