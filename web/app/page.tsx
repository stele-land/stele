import { CaptureForm } from "./CaptureForm";
import { Console } from "./Console";
import { CopyCommand } from "./CopyCommand";
import { Feed } from "./Feed";
import { Stage } from "./Stage";
import { Steps } from "./Steps";

const REPO = "https://github.com/stele-land/stele";
const REALM = "https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v2";

function Mark() {
  return (
    <svg width="16" height="20" viewBox="0 0 16 20" aria-hidden="true">
      <path d="M1 19.5V8a7 7 0 0 1 14 0v11.5Z" fill="currentColor" />
      <path d="M4.5 11h7M4.5 14h7" stroke="#000" strokeWidth="1.4" />
    </svg>
  );
}

export default function Home() {
  return (
    <>
      <header className="nav">
        <div className="wrap nav-in">
          <a className="brand" href="/">
            <Mark />
            Stele
          </a>
          <nav aria-label="Main">
            <a href="#how">How it works</a>
            <a href="#feed">Feed</a>
            <a href="#verify">Verify</a>
            <a href={REPO}>GitHub</a>
            <a className="nav-gno" href={REALM}>
              Built on gno.land
            </a>
          </nav>
        </div>
      </header>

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
          <Feed />
          <p className="console-caption">Examples: the accounts, pages and posts are made up.</p>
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

        <section className="wrap section verify" id="verify" aria-labelledby="verify-title">
          <h2 id="verify-title">Check any receipt in one command.</h2>
          <p className="lead">
            The script rebuilds the signed message, checks each signature and the quorum, then the text against
            its hash. Python and OpenSSL, nothing from us.
          </p>
          <CopyCommand command="python3 docs/verify.py --realm gno.land/r/…/stele --capture 42" />
        </section>
      </main>

      <footer className="wrap footer">
        <p className="wordmark" aria-hidden="true">
          STELE
        </p>
        <div className="footer-row">
          <span>Public memory for what gets deleted. Built on gno.land, written in Gno.</span>
          <nav aria-label="Footer">
            <a href="#feed">Feed</a>
            <a href={REALM}>Realm</a>
            <a href={REPO}>Source</a>
          </nav>
        </div>
      </footer>
    </>
  );
}
