"use client";

import { useEffect, useState } from "react";

function check(raw: string): string | null {
  try {
    const u = new URL(raw.trim());
    if (u.protocol === "https:" || u.protocol === "http:") return null;
  } catch {}
  return "Paste a full link, starting with https://";
}

export function CaptureForm() {
  const [url, setUrl] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [bookmarklet, setBookmarklet] = useState("");

  useEffect(() => {
    const shared = new URLSearchParams(window.location.search).get("url");
    if (shared) setUrl(shared);
    setBookmarklet(
      `javascript:location.href=${JSON.stringify(window.location.origin + "/?url=")}+encodeURIComponent(location.href)`,
    );
  }, []);

  function submit(e: React.FormEvent) {
    e.preventDefault();
    const problem = check(url);
    setError(problem);
    if (problem) return;
    window.dispatchEvent(new CustomEvent("stele:capture", { detail: url.trim() }));
    document.getElementById("demo")?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  return (
    <div>
      <form className="capture" onSubmit={submit} noValidate>
        <label className="sr-only" htmlFor="url">
          Link to a web page or an X post
        </label>
        <input
          id="url"
          type="url"
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          placeholder="Paste a link to a page or an X post"
          value={url}
          onChange={(e) => {
            setUrl(e.target.value);
            setError(null);
          }}
        />
        <button type="submit">Capture</button>
      </form>
      <p className="capture-note" role="status" data-error={error ? "true" : undefined}>
        {error ?? "Captures open with the realm. Until then you see a simulation of yours."}
      </p>
      {bookmarklet && (
        <p className="capture-note">
          Or drag{" "}
          <a className="bookmarklet" href={bookmarklet} onClick={(e) => e.preventDefault()}>
            Capture with Stele
          </a>{" "}
          to your bookmarks bar.
        </p>
      )}
    </div>
  );
}
