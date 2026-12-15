import type { Metadata } from "next";
import { Feed } from "../Feed";
import { DemoNote, GnowebLink } from "../SiteChrome";
import { feedItems } from "@/lib/data";

export const metadata: Metadata = { title: "Feed of what changed | Stele" };

export default function FeedPage() {
  return (
    <main className="wrap page">
      <div className="page-head">
        <div>
          <h1 className="page-title">The feed of what changed</h1>
          <p className="lead">
            Every deletion and every rewrite the witnesses certified, next to what was said before. It is read from
            the realm, with no database of ours in between.
          </p>
        </div>
        <GnowebLink path="feed" label="Same feed on gnoweb" />
      </div>
      <DemoNote>These entries are examples. The real feed fills up once the realm is live.</DemoNote>
      <Feed items={feedItems()} />
    </main>
  );
}
