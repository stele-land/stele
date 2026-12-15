import type { Metadata } from "next";
import { DemoNote, GnowebLink } from "../SiteChrome";
import { RegisterForm } from "./RegisterForm";
import { WITNESSES } from "@/lib/data";
import { PARAMS } from "@/lib/site";

export const metadata: Metadata = { title: "Witnesses | Stele" };

export default function WitnessesPage() {
  return (
    <main className="wrap page">
      <div className="page-head">
        <div>
          <h1 className="page-title">Witnesses</h1>
          <p className="lead">
            Witnesses are the machines that fetch pages and sign what they saw. Each one has put up a bond, and its
            whole record is public: every receipt it signed, every time it disagreed.
          </p>
        </div>
        <GnowebLink path="witnesses" label="Witnesses on gnoweb" />
      </div>
      <DemoNote>
        For the hackathon, the five witnesses are run by the Stele team, so the rule of one witness per operator in
        a quorum is off on the testnet. Independent operators are the next step.
      </DemoNote>

      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>Witness</th>
              <th>Operator</th>
              <th>Bond</th>
              <th>Receipts signed</th>
              <th>Disagreed</th>
              <th>Slashed</th>
              <th>Since</th>
            </tr>
          </thead>
          <tbody>
            {WITNESSES.map((w) => (
              <tr key={w.name}>
                <td>
                  <span className="live-dot" aria-hidden="true" />
                  <span className="mono">{w.name}</span>
                </td>
                <td>{w.operator}</td>
                <td>{w.bond} GNOT</td>
                <td>{w.signed}</td>
                <td>{w.dissent}</td>
                <td>{w.slashed}</td>
                <td>{w.since}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <section className="split" id="join" aria-labelledby="join-title">
        <div>
          <h2 className="h2" id="join-title">
            Become a witness
          </h2>
          <p className="lead">
            The more independent witnesses there are, the less anyone has to trust any single one. Running one takes a
            small server and a bond.
          </p>
          <ol className="join-steps">
            <li>
              <b>Run the witness program</b>
              <span>
                It is open source and written in Go. It reads captures from the realm with qeval, fetches the pages
                and signs. The release ships with the live realm.
              </span>
            </li>
            <li>
              <b>Sign the registration proof</b>
              <span>
                The witness signs your wallet address, the chain, the realm and your operator name with its Ed25519
                key, so nobody can register your key for themselves.
              </span>
            </li>
            <li>
              <b>Put up the bond with Adena</b>
              <span>
                {PARAMS.bond} GNOT, locked while you are a witness. A witness that signs two different versions of the
                same window can be reported on chain; slashing the bond for it comes in a later version.
              </span>
            </li>
            <li>
              <b>Leave when you want</b>
              <span>
                Asking to leave stops your witness at once. The bond stays locked {PARAMS.exitDelayHours} hours so any
                evidence of cheating can still come in, then you withdraw it in one call.
              </span>
            </li>
          </ol>
          <p className="fineprint">These are the v2 parameters. The realm admin can adjust them.</p>
        </div>
        <RegisterForm />
      </section>
    </main>
  );
}
