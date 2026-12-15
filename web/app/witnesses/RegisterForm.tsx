"use client";

import { useState } from "react";
import { PARAMS } from "@/lib/site";

const B64 = /^[A-Za-z0-9+/]+={0,2}$/;

export function RegisterForm() {
  const [pubkey, setPubkey] = useState("");
  const [operator, setOperator] = useState("");
  const [proof, setProof] = useState("");
  const [errors, setErrors] = useState<string[]>([]);
  const [call, setCall] = useState<string | null>(null);

  function submit(e: React.FormEvent) {
    e.preventDefault();
    const problems: string[] = [];
    if (pubkey.length !== 44 || !B64.test(pubkey)) problems.push("The public key is 32 bytes in base64: 44 characters.");
    if (!operator.trim() || operator.length > 64) problems.push("Name the operator in 64 characters or fewer.");
    if (proof.length !== 88 || !B64.test(proof)) problems.push("The proof is a 64-byte signature in base64: 88 characters.");
    setErrors(problems);
    if (problems.length) {
      setCall(null);
      return;
    }
    setCall(
      `RegisterWitness(${JSON.stringify(pubkey)}, ${JSON.stringify(operator.trim())}, ${JSON.stringify(proof)})  -send ${PARAMS.bond * 1_000_000}ugnot`,
    );
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <label>
        <span>Witness public key (Ed25519, base64)</span>
        <input className="mono" value={pubkey} onChange={(e) => setPubkey(e.target.value.trim())} spellCheck={false} />
      </label>
      <label>
        <span>Operator</span>
        <input value={operator} onChange={(e) => setOperator(e.target.value)} placeholder="Your name or your organization" />
        <small>Shown next to every receipt your witness signs.</small>
      </label>
      <label>
        <span>Registration proof (base64)</span>
        <input className="mono" value={proof} onChange={(e) => setProof(e.target.value.trim())} spellCheck={false} />
        <small>The witness signs it with its key for your wallet, this chain and this realm.</small>
      </label>
      {errors.length > 0 && (
        <ul className="form-errors" role="alert">
          {errors.map((er) => (
            <li key={er}>{er}</li>
          ))}
        </ul>
      )}
      <button className="btn" type="submit">
        Register with Adena · {PARAMS.bond} GNOT bond
      </button>
      {call && (
        <div className="call" role="status">
          <p>
            <b>Simulation.</b> Nothing was sent. Once the realm is live, Adena will ask you to sign:
          </p>
          <pre className="mono">{call}</pre>
        </div>
      )}
    </form>
  );
}
