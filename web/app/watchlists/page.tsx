import type { Metadata } from "next";
import { DemoNote, GnowebLink } from "../SiteChrome";
import { WatchlistForm } from "./WatchlistForm";
import { WATCHLISTS } from "@/lib/data";

export const metadata: Metadata = { title: "Watchlists | Stele" };

function every(min: number): string {
  if (min % 1440 === 0) return min === 1440 ? "every day" : `every ${min / 1440} days`;
  if (min % 60 === 0) return min === 60 ? "every hour" : `every ${min / 60} hours`;
  return `every ${min} minutes`;
}

export default function WatchlistsPage() {
  return (
    <main className="wrap page">
      <div className="page-head">
        <div>
          <h1 className="page-title">Watchlists</h1>
          <p className="lead">
            A watchlist keeps an eye on pages and X accounts for you. Witnesses check them on a schedule and certify
            every change. Anyone can create one and anyone can add to its pot.
          </p>
        </div>
        <GnowebLink path="lists" label="All lists on gnoweb" />
      </div>
      <DemoNote>These lists are examples. Creating and funding one opens when the realm is live.</DemoNote>

      <div className="lists">
        {WATCHLISTS.map((l) => (
          <article className="list-card" key={l.id} id={`list-${l.id}`}>
            <div className="list-head">
              <h2 className="h3">{l.name}</h2>
              <span className="mono list-id">list #{l.id}</span>
            </div>
            <ul className="list-targets">
              {l.targets.map((t) => (
                <li key={t} className="mono">
                  {t.replace(/^https:\/\//, "")}
                </li>
              ))}
            </ul>
            <dl className="list-stats">
              <div>
                <dt>Checks</dt>
                <dd>{every(l.everyMinutes)}</dd>
              </div>
              <div>
                <dt>Pot</dt>
                <dd>{l.pot} GNOT</dd>
              </div>
              <div>
                <dt>Changes caught</dt>
                <dd>
                  {l.receipts.map((id, i) => (
                    <span key={id}>
                      {i > 0 && ", "}
                      <a href={`/receipts/${id}`}>#{id}</a>
                    </span>
                  ))}
                </dd>
              </div>
            </dl>
            <div className="list-actions">
              <button className="btn-quiet" type="button" disabled title="Opens when the realm is live">
                Add to the pot
              </button>
              <GnowebLink path={`list/${l.id}`} />
            </div>
          </article>
        ))}
      </div>

      <section className="split" aria-labelledby="new-title">
        <div>
          <h2 className="h2" id="new-title">
            Start a watchlist
          </h2>
          <p className="lead">
            You sign two calls with your Adena wallet: one creates the list, the other puts GNOT in its pot. The pot
            pays the witnesses for each check.
          </p>
          <ul className="ticks">
            <li>Checks run at least every hour, in steps of five minutes.</li>
            <li>Web pages, terms of service, press articles and X accounts.</li>
            <li>The list and its history are public on gno.land.</li>
          </ul>
        </div>
        <WatchlistForm />
      </section>
    </main>
  );
}
