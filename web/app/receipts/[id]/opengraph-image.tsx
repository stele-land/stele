import { ImageResponse } from "next/og";
import { RECEIPTS, STATUS_LABEL, current, receipt } from "@/lib/data";

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";
export const alt = "A Stele receipt: what was said, kept on gno.land";

export function generateStaticParams() {
  return RECEIPTS.map((r) => ({ id: String(r.id) }));
}

export default async function Image({ params }: { params: Promise<{ id: string }> }) {
  const r = receipt(Number((await params).id));
  const text = r?.checks[0].text ?? "";
  const status = r ? current(r).status : "available";
  const gone = status !== "available";
  const tone = status === "modified" ? "#f5a524" : gone ? "#ff6166" : "#a1a1a1";

  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "space-between",
          background: "#000",
          color: "#ededed",
          padding: "64px 72px",
          fontFamily: "sans-serif",
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", fontSize: 28, color: "#a1a1a1" }}>
          <span style={{ color: "#ededed" }}>{r?.source}</span>
          <span
            style={{
              display: "flex",
              padding: "6px 18px",
              borderRadius: 999,
              border: `1px solid ${tone}`,
              color: tone,
            }}
          >
            {STATUS_LABEL[status]}
          </span>
        </div>
        <div
          style={{
            display: "flex",
            fontSize: text.length > 60 ? 64 : 80,
            lineHeight: 1.05,
            letterSpacing: "-0.04em",
            color: "#ededed",
          }}
        >
          {text}
        </div>
        <div style={{ display: "flex", justifyContent: "space-between", fontSize: 26, color: "#8a8a8a" }}>
          <span style={{ display: "flex", color: "#ededed", fontWeight: 600 }}>Stele</span>
          <span style={{ display: "flex", color: "#3e8bff" }}>Carved on gno.land · receipt #{r?.id}</span>
        </div>
      </div>
    ),
    size,
  );
}
