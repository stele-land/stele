export type SourceKind = "post" | "page";

// The text witnesses hash (docs/CONTRACT.md): an X post is "@handle", a
// newline, then the post text; a web page is its extracted text.
export function normalizedText(kind: SourceKind, source: string, text: string): string {
  return kind === "post" ? `@${source.replace(/^@/, "")}\n${text}` : text;
}

export async function sha256Hex(text: string): Promise<string> {
  const d = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text));
  return Array.from(new Uint8Array(d), (b) => b.toString(16).padStart(2, "0")).join("");
}
