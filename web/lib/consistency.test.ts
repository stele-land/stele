import assert from "node:assert/strict";
import { test } from "node:test";
import { RECEIPTS, normalized, receipt } from "./data.ts";
import { textHash } from "./hash.ts";
import { sha256Hex } from "./normalize.ts";
import { GNOWEB, REALM_PATH, verifyCommand } from "./site.ts";

test("the browser and the receipt page hash the same text", async () => {
  for (const r of RECEIPTS) {
    for (const c of r.checks) {
      if (c.text) assert.equal(await sha256Hex(normalized(r, c.text)), textHash(r, c.text), `receipt ${r.id}`);
    }
  }
});

test("receipt 42 hashes the handle, a newline and the post", async () => {
  const r = receipt(42)!;
  const text = r.checks[0].text!;
  assert.equal(normalized(r, text), `@harbor_council\n${text}`);
  assert.equal(await sha256Hex(`@harbor_council\n${text}`), textHash(r, text));
});

test("the verify command and gnoweb use the same realm path", () => {
  assert.ok(verifyCommand(42).includes(`--realm ${REALM_PATH} `));
  assert.equal(GNOWEB, `https://onyx.testnets.gno.land${REALM_PATH.slice("gno.land".length)}`);
});
