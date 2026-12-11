import type { Node as PMNode } from "@tiptap/pm/model";

// Figures of the document overview's outline tab, like Gutenberg's document information.

export type OutlineHeading = {
  level: number;
  text: string;
  // A level more than one below the previous heading (H2 then H4). The page title is the H1.
  skipped: boolean;
};

const PAGE_TITLE_LEVEL = 1;

export function headingOutline(doc: PMNode): OutlineHeading[] {
  const headings: OutlineHeading[] = [];
  let previous = PAGE_TITLE_LEVEL;
  doc.descendants((node) => {
    if (node.type.name !== "heading") return !node.isTextblock;
    const level = Number(node.attrs.level) || 2;
    headings.push({ level, text: node.textContent.trim(), skipped: level > previous + 1 });
    previous = level;
    return false;
  });
  return headings;
}

// Document position before the n-th heading, to select it from the outline.
export function headingPos(doc: PMNode, n: number): number | null {
  let seen = 0;
  let found: number | null = null;
  doc.descendants((node, pos) => {
    if (found !== null) return false;
    if (node.type.name === "heading" && seen++ === n) found = pos;
    return !node.isTextblock;
  });
  return found;
}

// Words per minute of silent reading, the usual estimate for web text.
export const READING_RATE = 200;

export type DocumentCounts = { words: number; characters: number; readingMinutes: number };

// Words and characters (spaces included) of the text blocks; text in theme block props is not
// counted, as it is not part of the reading flow.
export function documentCounts(doc: PMNode): DocumentCounts {
  let words = 0;
  let characters = 0;
  doc.descendants((node) => {
    if (!node.isTextblock) return true;
    const text = node.textContent;
    words += text.match(/\S+/gu)?.length ?? 0;
    characters += [...text].length;
    return false;
  });
  return { words, characters, readingMinutes: Math.round(words / READING_RATE) };
}
