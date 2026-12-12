import { createElement, type ReactNode } from "react";
import type { BlockContextValue } from "./block-context";
import { linkRel, safeUrl } from "./safe-url";

// Rich text as React elements: never an HTML string, so React escapes the text and only the four marks
// can make an element. It is all the public site loads, so it is small and reads only what it draws: the
// stored form is normalised and validated on the way in (rich.ts, core/richtext). A link whose address
// safeUrl refuses keeps its text.

const TAGS = { bold: "strong", italic: "em", code: "code" } as const;

type Node = { text?: unknown; marks?: { type: string; attrs?: { href?: unknown } }[] };

export function renderRich(value: unknown): ReactNode[] {
  const nodes = (Array.isArray(value) ? value : []) as Node[];
  return nodes.flatMap((node, key) => {
    if (typeof node?.text !== "string") return [];
    // The first mark is the outermost.
    return (node.marks ?? []).reduceRight<ReactNode>((child, mark) => {
      const Tag = TAGS[mark.type as keyof typeof TAGS];
      if (Tag) return <Tag key={key}>{child}</Tag>;
      const href = mark.type === "link" ? safeUrl(mark.attrs?.href) : null;
      if (href === null) return child;
      return (
        <a key={key} href={href} rel={linkRel(href) ?? undefined}>
          {child}
        </a>
      );
    }, node.text) as ReactNode;
  });
}

// What EditableText shows where nothing is edited: the escaped text, or the marks of a rich value (the
// only prop that is a list). A prop that is not required and is empty renders nothing, so the page has no
// empty element.
export function renderStatic(
  block: BlockContextValue,
  prop: string,
  as?: string,
  className?: string,
): ReactNode {
  const value = block.attrs[prop];
  const required = block.schema?.required?.includes(prop) === true;
  if (Array.isArray(value)) {
    const nodes = renderRich(value);
    return nodes.length === 0 && !required ? null : createElement(as ?? "span", { className }, ...nodes);
  }
  const text = typeof value === "string" ? value : "";
  if (text === "" && !required) return null;
  return as ? createElement(as, { className }, text) : text;
}
