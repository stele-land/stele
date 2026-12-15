import { createHash } from "node:crypto";
import { normalized, type Receipt } from "./data.ts";

export function textHash(r: Receipt, text: string): string {
  return createHash("sha256").update(normalized(r, text)).digest("hex");
}

const B32 = "abcdefghijklmnopqrstuvwxyz234567";

// IPFS CIDv1, raw codec, sha2-256, base32: how the contract addresses texts.
export function textCid(hashHex: string): string {
  const bytes = Buffer.concat([Buffer.from([0x01, 0x55, 0x12, 0x20]), Buffer.from(hashHex, "hex")]);
  let bits = 0;
  let value = 0;
  let out = "";
  for (const b of bytes) {
    value = (value << 8) | b;
    bits += 8;
    while (bits >= 5) {
      out += B32[(value >>> (bits - 5)) & 31];
      bits -= 5;
    }
  }
  if (bits > 0) out += B32[(value << (5 - bits)) & 31];
  return "b" + out;
}
