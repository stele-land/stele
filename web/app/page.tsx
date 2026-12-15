import { CaptureForm } from "./CaptureForm";
import { Console } from "./Console";
import { CopyCommand } from "./CopyCommand";
import { Feed } from "./Feed";
import { feedItems } from "@/lib/data";
import { EXAMPLE_CAPTURE, PARAMS, verifyCommand } from "@/lib/site";
import { Stage } from "./Stage";
import { Steps } from "./Steps";

export default function Home() {
  return (
    <>

      <main>
        <section className="hero">
          <div className="wrap">
            <Stage />
          </div>
          <div className="wrap hero-head">
            <h1>Deleted is not gone.</h1>
            <div className="hero-side">
              <p className="lead">
                Stele keeps a public record on gno.land. Paste a link: five independent witnesses fetch it, and when
                three of them sign the same text, it is carved into the Stele realm, where it stays after the author
                deletes it.
              </p>
              <CaptureForm />
            </div>
          </div>
        </section>

        <section className="wrap section" id="how" aria-labelledby="steps-title">
          <h2 id="steps-title">How a receipt is made</h2>
          <Steps />
        </section>

        <section className="wrap section" id="feed" aria-labelledby="feed-title">
          <h2 id="feed-title">The feed of what changed</h2>
          <p className="lead">
            Every deletion and every rewrite, next to what was said before, with the witnesses who signed it.
          </p>
          <Feed items={feedItems()} />
          <p className="console-caption">
            Examples: the accounts, pages and posts are made up. <a href="/feed">Open the full feed →</a>
          </p>
        </section>

        <section className="wrap section" id="demo" aria-labelledby="demo-title">
          <h2 id="demo-title">Watch a capture</h2>
          <p className="lead">What the witnesses do, line by line. Paste your own link above to replay it.</p>
          <Console />
        </section>

        <section className="wrap section" aria-labelledby="why-title">
          <h2 id="why-title">Built so no one has to trust us</h2>
          <dl className="facts">
            <div>
              <dt>No operator</dt>
              <dd>
                Receipts live in a gno.land realm, copied by every node of the chain. There is no server to seize.
              </dd>
            </div>
            <div>
              <dt>No private API</dt>
              <dd>
                Witnesses read public pages like your browser does. Politwoops stopped when Twitter cut what it
                relied on.
              </dd>
            </div>
            <div>
              <dt>No single witness</dt>
              <dd>Three must sign the same text, and each puts up a bond to take part.</dd>
            </div>
            <div>
              <dt>No app needed to read it</dt>
              <dd>
                gnoweb renders every receipt as a page, and any gno.land node answers a qeval query for it.
              </dd>
            </div>
          </dl>
        </section>

        <section className="wrap section" aria-labelledby="join-title">
          <h2 id="join-title">Take part</h2>
          <div className="cta-grid">
            <a className="cta" href="/watchlists">
              <h3>Start a watchlist</h3>
              <p>
                Pages and X accounts checked on a schedule. Anyone can create one and add GNOT to its pot to pay the
                witnesses.
              </p>
              <span>Watchlists →</span>
            </a>
            <a className="cta" href="/witnesses#join">
              <h3>Become a witness</h3>
              <p>
                Run the open-source witness on a small server, put up a {PARAMS.bond} GNOT bond, and sign what you
                see.
              </p>
              <span>Witnesses →</span>
            </a>
            <a className="cta" href="/verify">
              <h3>Verify a receipt</h3>
              <p>One script, Python and OpenSSL. It checks every signature and the text without asking us anything.</p>
              <span>Verify →</span>
            </a>
          </div>
        </section>

        <section className="wrap section verify" id="verify" aria-labelledby="verify-title">
          <h2 id="verify-title">Check any receipt in one command.</h2>
          <p className="lead">
            The script rebuilds the signed message, checks each signature and the quorum, then the text against
            its hash. Python and OpenSSL, nothing from us.
          </p>
          <CopyCommand command={verifyCommand()} />
          <p className="fineprint">Capture {EXAMPLE_CAPTURE} is an example: use the number shown on a receipt.</p>
        </section>
      </main>

    </>
  );
}
