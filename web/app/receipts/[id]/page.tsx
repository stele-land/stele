import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { CopyCommand } from "../../CopyCommand";
import { DemoNote, GnowebLink } from "../../SiteChrome";
import {
  RECEIPTS,
  STATUS_LABEL,
  WATCHLISTS,
  current,
  lastText,
  receipt,
} from "@/lib/data";
import { textCid, textHash } from "@/lib/hash";
import { REALM_PATH, verifyCommand } from "@/lib/site";

export function generateStaticParams() {
  return RECEIPTS.map((r) => ({ id: String(r.id) }));
}

export async function generateMetadata({ params }: { params: Promise<{ id: string }> }): Promise<Metadata> {
  const r = receipt(Number((await params).id));
  if (!r) return {};
  const status = STATUS_LABEL[current(r).status].toLowerCase();
  return {
    title: `${r.source}: ${status}, still on record | Stele`,
    description: `"${lastText(r)}" Certified by Stele witnesses on gno.land.`,
  };
}

export default async function ReceiptPage({ params }: { params: Promise<{ id: string }> }) {
  const r = receipt(Number((await params).id));
  if (!r) notFound();
  const now = current(r);
  const gone = now.status !== "available";
  const text = lastText(r);
  const firstText = r.checks[0].text ?? "";
  const hash = textHash(r, firstText);
  const list = WATCHLISTS.find((l) => l.id === r.list);
  const share = `https://x.com/intent/post?text=${encodeURIComponent(
    `${r.source} said this, then it was ${STATUS_LABEL[now.status].toLowerCase()}. Still on record:`,
  )}&url=${encodeURIComponent(`https://stele.land/receipts/${r.id}`)}`;

  return (
    <main className="wrap page">
      <DemoNote>
        Witnesses are run by the Stele team for this demo, and this receipt is an example. Independent operators come
        next.
      </DemoNote>

      <div className="receipt-head">
        <div>
          <p className="receipt-source">
            <b>{r.source}</b>
            <span>{r.kind === "post" ? "Post on X" : "Web page"}</span>
          </p>
          <span className="pill" data-kind={now.status}>
            {STATUS_LABEL[now.status]} · {now.at}
          </span>
        </div>
        <div className="receipt-actions">
          <a className="btn-quiet" href={share}>
            Share on X
          </a>
          <GnowebLink path={`receipt/${r.id}`} />
        </div>
      </div>

      <blockquote className="receipt-quote" data-gone={gone}>
        {now.status === "modified" ? firstText : text}
      </blockquote>
      {now.status === "modified" && (
        <div className="feed-diff receipt-diff">
          <p className="del">
            <span aria-hidden="true">−</span>
            <s>{firstText}</s>
          </p>
          <p className="add">
            <span aria-hidden="true">+</span>
            {now.text}
          </p>
        </div>
      )}

      <div className="receipt-grid">
        <section aria-labelledby="history-title">
          <h2 className="h3" id="history-title">
            History
          </h2>
          <ol className="timeline">
            {r.checks.map((c, i) => {

              return (
                <li key={c.at} data-kind={c.status}>
                  <span className="dot" aria-hidden="true" />
                  <div>
                    <p className="timeline-head">
                      <b>{i === 0 ? "First receipt" : STATUS_LABEL[c.status]}</b>
                      <time>{c.at}</time>
                    </p>
                    <p className="timeline-meta">
                      <span className="marks" aria-hidden="true">
                        {[1, 2, 3, 4, 5].map((n) => (
                          <i key={n} data-on={c.signed.includes(n)} />
                        ))}
                      </span>
                      Signed by {c.signed.map((n) => `witness-${n}`).join(", ")}
                    </p>
                    <p className="timeline-hash mono">
                      {c.text
                        ? `sha256 ${textHash(r, c.text).slice(0, 16)}…`
                        : `no text: ${STATUS_LABEL[c.status].toLowerCase()}`}
                    </p>
                  </div>
                </li>
              );
            })}
          </ol>
        </section>

        <aside className="facts-card" aria-label="Receipt details">
          <dl>
            <div>
              <dt>Capture</dt>
              <dd className="mono">#{r.id}</dd>
            </div>
            <div>
              <dt>Source</dt>
              <dd className="break">{r.url}</dd>
            </div>
            <div>
              <dt>Realm</dt>
              <dd className="mono accent">{REALM_PATH}</dd>
            </div>
            <div>
              <dt>Text hash, first receipt</dt>
              <dd className="mono break">{hash}</dd>
            </div>
            <div>
              <dt>Text on IPFS</dt>
              <dd className="mono break">{textCid(hash)}</dd>
            </div>
            <div>
              <dt>Quorum</dt>
              <dd>3 of 5 witnesses, same text in the same 5-minute window</dd>
            </div>
            {list && (
              <div>
                <dt>Watchlist</dt>
                <dd>
                  <a href={`/watchlists#list-${list.id}`}>{list.name}</a>
                </dd>
              </div>
            )}
          </dl>
        </aside>
      </div>

      <section className="receipt-verify" aria-labelledby="verify-title">
        <h2 className="h3" id="verify-title">
          Check it without trusting us
        </h2>
        <p>
          The script rebuilds the message each witness signed, checks the signatures and the quorum, then checks the
          text against its hash. <a href="/verify">How it works →</a>
        </p>
        <CopyCommand command={verifyCommand(r.id)} />
        <p className="fineprint">
          Receipt #{r.id} is an example, so this command finds it only once real receipts exist. Use the number of
          the receipt you want to check.
        </p>
      </section>
    </main>
  );
}
