import { canonical } from "./autosave";

// What a stored value says, for a person comparing two revisions: the words of a block document rather
// than its JSON.

type Node = { type?: string; text?: string; attrs?: Record<string, unknown>; content?: Node[] };

function nodeText(node: Node): string {
  if (typeof node.text === "string") return node.text;
  const inline = node.content?.every((child) => typeof child.text === "string");
  // A theme block writes its text in its props, plain or rich (a list of text nodes).
  const own = Object.entries(node.attrs ?? {}).map(([name, value]) => {
    if (Array.isArray(value)) return (value as Node[]).map(nodeText).join("");
    return name !== "id" && typeof value === "string" ? value : "";
  });
  const inner = (node.content ?? []).map(nodeText).join(inline ? "" : "\n");
  return [...own, inner].filter(Boolean).join("\n");
}

export function textOf(value: unknown): string {
  if (value === undefined || value === null) return "";
  if (Array.isArray(value)) return value.map(textOf).filter(Boolean).join("\n");
  if (typeof value !== "object") return String(value);
  return "type" in value ? nodeText(value as Node) : JSON.stringify(value);
}

export type Change = { pointer: string; from?: unknown; to?: unknown };

// The fields that differ between two versions of an entry's data.
export const changesBetween = (from: Record<string, unknown>, to: Record<string, unknown>): Change[] =>
  [...new Set([...Object.keys(from), ...Object.keys(to)])]
    .filter((key) => canonical(from[key]) !== canonical(to[key]))
    .map((key) => ({ pointer: `/data/${key}`, from: from[key], to: to[key] }));
