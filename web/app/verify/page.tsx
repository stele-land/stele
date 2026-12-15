import type { Metadata } from "next";
import { CopyCommand } from "../CopyCommand";
import { GnowebLink } from "../SiteChrome";
import { EXAMPLE_CAPTURE, REPO, verifyCommand } from "@/lib/site";

export const metadata: Metadata = { title: "Verify a receipt yourself | Stele" };

const STEPS = [
  {
    title: "Read the receipt from any gno.land node",
    text: "A qeval query returns the receipt: the status, the text hash, the window and the witness signatures. No Stele server is involved.",
  },
  {
    title: "Rebuild what each witness signed",
    text: "The message is the chain, the realm path, the capture, the window, the status, the normalization version and the text hash, in a fixed byte order. Anyone can rebuild it from the receipt.",
  },
  {
    title: "Check the signatures and the quorum",
    text: "Each signature must be valid for a registered witness key, and at least three different witnesses must have signed the same message.",
  },
  {
    title: "Check the text against its hash",
    text: "Short texts are stored on chain, longer ones on IPFS. Either way the sha256 of the text must match the certified hash, so any copy will do.",
  },
];

export default function VerifyPage() {
  return (
    <main className="wrap page">
      <div className="page-head">
        <div>
          <h1 className="page-title">Verify a receipt yourself</h1>
          <p className="lead">
            You don&apos;t have to trust this website, or us. Everything a receipt claims can be checked from the chain
            with one script that needs only Python and OpenSSL.
          </p>
        </div>
        <GnowebLink />
      </div>

      <CopyCommand command={verifyCommand()} />
      <p className="fineprint">
        Capture {EXAMPLE_CAPTURE} is an example: replace it with the number shown on the receipt. The script lives in
        the <a href={REPO}>repository</a>, with a step-by-step guide in docs/VERIFY.md.
      </p>

      <ol className="verify-steps">
        {STEPS.map((s, i) => (
          <li key={s.title}>
            <span className="mono">{String(i + 1).padStart(2, "0")}</span>
            <div>
              <h2 className="h3">{s.title}</h2>
              <p>{s.text}</p>
            </div>
          </li>
        ))}
      </ol>
    </main>
  );
}
