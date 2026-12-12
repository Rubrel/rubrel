import { safeUrl } from "./safe-url";

// Rich text of a block prop (x-rubrel-inline "rich", ADR 0040): an array of ProseMirror text nodes
// with the marks bold, italic, code and link. It is stored as JSON, never as HTML. The published shape
// is urn:rubrel:schema:inline-rich; core/richtext reads it in Go, and both are tested on one corpus.

export type RichMark =
  { type: "bold" } | { type: "italic" } | { type: "code" } | { type: "link"; attrs: { href: string } };
export type RichNode = { type: "text"; text: string; marks?: RichMark[] };
export type RichText = RichNode[];

// The one order marks are stored and rendered in, outermost first.
const ORDER = ["link", "bold", "italic", "code"] as const;

function readMark(raw: unknown): RichMark | null {
  const mark = raw as { type?: unknown; attrs?: { href?: unknown } } | null;
  if (mark?.type === "bold" || mark?.type === "italic" || mark?.type === "code") return { type: mark.type };
  if (mark?.type !== "link") return null;
  const href = safeUrl(mark.attrs?.href);
  return href === null ? null : { type: "link", attrs: { href } };
}

// At most one mark of each type, in the stored order; code takes no other mark with it.
function readMarks(raw: unknown): RichMark[] {
  const marks = (Array.isArray(raw) ? raw : []).map(readMark).filter((mark) => mark !== null);
  const code = marks.find((mark) => mark.type === "code");
  if (code) return [code];
  return ORDER.flatMap((type) => marks.find((mark) => mark.type === type) ?? []);
}

export const sameMarks = (a: RichMark[] | undefined, b: RichMark[] | undefined) =>
  JSON.stringify(a ?? []) === JSON.stringify(b ?? []);

// Whatever is stored (the API validates it, but a renderer never trusts it) made into the one stored
// form: text nodes only, known marks, safe links, equal neighbours merged, no empty node.
export function readRich(value: unknown): RichText {
  if (typeof value === "string") return value === "" ? [] : [{ type: "text", text: value }];
  const result: RichText = [];
  for (const raw of Array.isArray(value) ? value : []) {
    const node = raw as { type?: unknown; text?: unknown; marks?: unknown } | null;
    if (node?.type !== "text" || typeof node.text !== "string" || node.text === "") continue;
    const marks = readMarks(node.marks);
    const previous = result.at(-1);
    if (previous && sameMarks(previous.marks, marks)) previous.text += node.text;
    else result.push({ type: "text", text: node.text, ...(marks.length > 0 && { marks }) });
  }
  return result;
}

export const richPlainText = (value: unknown): string =>
  readRich(value)
    .map((node) => node.text)
    .join("");
