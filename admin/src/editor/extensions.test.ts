import { getSchema } from "@tiptap/core";
import { MarkdownManager } from "@tiptap/markdown";
import { describe, expect, it } from "vitest";
import { coreExtensions, IDENTIFIED_BLOCKS } from "./extensions";
import { looksLikeMarkdown } from "./markdown-paste";

// Spec: ADR-0037 (single block editor; stable ids; Markdown in and out).
describe("editor schema", () => {
  const schema = getSchema(coreExtensions());

  it("gives every identified block type an id attribute", () => {
    for (const type of IDENTIFIED_BLOCKS) {
      expect(schema.nodes[type]?.spec.attrs, type).toHaveProperty("id");
    }
  });
});

describe("Markdown", () => {
  const markdown = new MarkdownManager({ extensions: coreExtensions() });

  it("parses Markdown structure into blocks", () => {
    const doc = markdown.parse("## Title\n\n- one\n- two\n\nSome **bold** text.");
    expect(doc.content?.map((node) => node.type)).toEqual(["heading", "bulletList", "paragraph"]);
  });

  it("round-trips through Markdown", () => {
    const source = "## Title\n\n- one\n- two\n\nSome **bold** text.";
    expect(markdown.serialize(markdown.parse(source)).trim()).toBe(source);
  });
});

describe("looksLikeMarkdown", () => {
  it.each([
    "# Title",
    "- item",
    "1. first",
    "> quote",
    "```\ncode",
    "a **bold** word",
    "[link](https://x.test)",
  ])("detects %j", (text) => expect(looksLikeMarkdown(text)).toBe(true));

  it.each(["Just a sentence.", "3 * 4 = 12", "price: 5 €"])("leaves plain text alone: %j", (text) =>
    expect(looksLikeMarkdown(text)).toBe(false),
  );
});
