import { getSchema } from "@tiptap/core";
import { describe, expect, it } from "vitest";
import { documentCounts, headingOutline, headingPos } from "./document-stats";
import { coreExtensions } from "./extensions";
import { createBlockRegistry } from "./registry";

// Spec: ADR-0037 (document overview: outline, word and character counts, reading time).
const must = <T>(value: T | null | undefined): T => {
  if (value === null || value === undefined) throw new Error("expected a value");
  return value;
};
const schema = getSchema(coreExtensions(createBlockRegistry()));
const h = (level: number, text: string) => ({
  type: "heading",
  attrs: { level },
  content: text ? [{ type: "text", text }] : [],
});
const p = (text: string) => ({ type: "paragraph", content: [{ type: "text", text }] });
const doc = schema.nodeFromJSON({
  type: "doc",
  content: [
    h(2, "Intro"),
    p("Hello brave new world"),
    { type: "section", content: [h(4, "Deep"), p("Two words")] },
    h(2, ""),
    h(3, "Back"),
  ],
});

describe("headingOutline", () => {
  it("lists headings in order, nested ones included, and flags skipped levels", () => {
    expect(headingOutline(doc)).toEqual([
      { level: 2, text: "Intro", skipped: false },
      { level: 4, text: "Deep", skipped: true },
      { level: 2, text: "", skipped: false },
      { level: 3, text: "Back", skipped: false },
    ]);
  });

  it("counts the page title as the level 1 heading", () => {
    expect(
      headingOutline(schema.nodeFromJSON({ type: "doc", content: [h(3, "Too deep")] }))[0]?.skipped,
    ).toBe(true);
  });

  it("finds the position of the n-th heading", () => {
    expect(doc.nodeAt(must(headingPos(doc, 1)))?.textContent).toBe("Deep");
    expect(headingPos(doc, 9)).toBeNull();
  });
});

describe("documentCounts", () => {
  it("counts words and characters of the text blocks, and the reading time", () => {
    expect(documentCounts(doc)).toEqual({ words: 9, characters: 43, readingMinutes: 0 });
    const long = schema.nodeFromJSON({ type: "doc", content: [p("word ".repeat(500).trim())] });
    expect(documentCounts(long).readingMinutes).toBe(3);
  });
});
