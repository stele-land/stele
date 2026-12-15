import { createHash } from "node:crypto";

export type Status = "available" | "deleted" | "modified" | "account";

export type Check = {
  at: string;
  status: Status;
  text?: string;
  signed: number[];
};

export type Receipt = {
  id: number;
  kind: "post" | "page";
  source: string;
  url: string;
  list?: number;
  checks: Check[];
};

export type Watchlist = {
  id: number;
  name: string;
  targets: string[];
  everyMinutes: number;
  pot: number;
  receipts: number[];
};

export type Witness = {
  name: string;
  operator: string;
  bond: number;
  signed: number;
  dissent: number;
  slashed: number;
  since: string;
};

export const RECEIPTS: Receipt[] = [
  {
    id: 42,
    kind: "post",
    source: "@harbor_council",
    url: "https://x.com/harbor_council/status/1867204415820392448",
    list: 1,
    checks: [
      { at: "12 Dec 2026, 09:05 UTC", status: "available", text: "We will keep the night ferry running all winter. No cuts.", signed: [1, 2, 4] },
      { at: "14 Dec 2026, 22:45 UTC", status: "deleted", signed: [1, 2, 3, 5] },
    ],
  },
  {
    id: 43,
    kind: "page",
    source: "northwind-energy.com/pledge",
    url: "https://northwind-energy.com/pledge",
    list: 2,
    checks: [
      { at: "3 Nov 2026, 14:20 UTC", status: "available", text: "We will be carbon neutral by 2030.", signed: [1, 2, 3, 4, 5] },
      { at: "9 Dec 2026, 06:00 UTC", status: "modified", text: "We are working toward lower emissions.", signed: [1, 3, 4, 5] },
    ],
  },
  {
    id: 44,
    kind: "post",
    source: "@metro_transit_ops",
    url: "https://x.com/metro_transit_ops/status/1863155230094471168",
    list: 1,
    checks: [
      {
        at: "30 Nov 2026, 11:10 UTC",
        status: "available",
        text: "Line 4 will reopen on Monday. The tunnel inspection found no damage.",
        signed: [2, 3, 4, 5],
      },
      { at: "8 Dec 2026, 19:30 UTC", status: "account", signed: [1, 2, 4] },
    ],
  },
  {
    id: 45,
    kind: "post",
    source: "@lakeside_mayor",
    url: "https://x.com/lakeside_mayor/status/1851029411240026112",
    checks: [
      { at: "28 Oct 2026, 18:45 UTC", status: "available", text: "The tap water is safe to drink.", signed: [1, 3, 5, 2] },
      { at: "29 Oct 2026, 07:10 UTC", status: "deleted", signed: [2, 3, 4] },
    ],
  },
];

export const WATCHLISTS: Watchlist[] = [
  {
    id: 1,
    name: "City transit and harbor accounts",
    targets: ["https://x.com/harbor_council", "https://x.com/metro_transit_ops"],
    everyMinutes: 60,
    pot: 180,
    receipts: [42, 44],
  },
  {
    id: 2,
    name: "Climate pledges of energy companies",
    targets: ["https://northwind-energy.com/pledge", "https://bluecrest-power.com/commitments"],
    everyMinutes: 360,
    pot: 64.5,
    receipts: [43],
  },
];

export const WITNESSES: Witness[] = [1, 2, 3, 4, 5].map((n) => ({
  name: `witness-${n}`,
  operator: "Stele team (demo)",
  bond: 100,
  signed: RECEIPTS.flatMap((r) => r.checks).filter((c) => c.signed.includes(n)).length,
  dissent: 0,
  slashed: 0,
  since: "1 Dec 2026",
}));

export function receipt(id: number): Receipt | undefined {
  return RECEIPTS.find((r) => r.id === id);
}

export function lastText(r: Receipt): string {
  return [...r.checks].reverse().find((c) => c.text)?.text ?? "";
}

export function current(r: Receipt): Check {
  return r.checks[r.checks.length - 1];
}

function handle(r: Receipt): string {
  return r.source.replace(/^@/, "");
}

export function normalized(r: Receipt, text: string): string {
  return r.kind === "post" ? `@${handle(r)}\n${text}` : text;
}

export function textHash(r: Receipt, text: string): string {
  return createHash("sha256").update(normalized(r, text)).digest("hex");
}

const B32 = "abcdefghijklmnopqrstuvwxyz234567";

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

export const STATUS_LABEL: Record<Status, string> = {
  available: "Available",
  deleted: "Deleted",
  modified: "Rewritten",
  account: "Account gone",
};

export type FeedItem = {
  id: number;
  kind: Exclude<Status, "available">;
  source: string;
  where: string;
  said: string;
  changed: string;
  witnesses: number;
  before: string;
  after?: string;
};

export function feedItems(): FeedItem[] {
  return RECEIPTS.map((r) => {
    const first = r.checks[0];
    const last = current(r);
    return {
      id: r.id,
      kind: last.status as FeedItem["kind"],
      source: r.source,
      where: r.kind === "post" ? "X" : "Web page",
      said: first.at.replace(/ \d{4},/, ","),
      changed: last.at.replace(/ \d{4},/, ","),
      witnesses: last.signed.length,
      before: first.text ?? "",
      after: last.status === "modified" ? last.text : undefined,
    };
  });
}
