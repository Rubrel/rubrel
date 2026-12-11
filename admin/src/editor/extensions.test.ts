import { getSchema } from "@tiptap/core";
import { MarkdownManager } from "@tiptap/markdown";
import { describe, expect, it } from "vitest";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { coreExtensions, IDENTIFIED_BLOCKS } from "./extensions";
import { looksLikeMarkdown } from "./markdown-paste";
import { createBlockRegistry } from "./registry";

const registry = createBlockRegistry();
registry.register(hero);

// Spec: ADR-0037 (single block editor; stable ids; Markdown in and out).
describe("editor schema", () => {
  const schema = getSchema(coreExtensions(registry));

  it("gives every identified block type an id attribute", () => {
    for (const type of [...IDENTIFIED_BLOCKS, "hero"]) {
      expect(schema.nodes[type]?.spec.attrs, type).toHaveProperty("id");
    }
  });
});

describe("registered blocks", () => {
  const schema = getSchema(coreExtensions(registry));

  it("derives a leaf node with one attribute per schema property", () => {
    const node = schema.nodes.hero;
    expect(node?.isAtom).toBe(true);
    expect(Object.keys(node?.spec.attrs ?? {})).toEqual(
      expect.arrayContaining(["headline", "intro", "ctaLabel", "ctaUrl", "tone", "fullWidth"]),
    );
  });

  it("accepts a document holding the block", () => {
    const doc = schema.nodeFromJSON({ type: "doc", content: [{ type: "hero", attrs: { headline: "Hi" } }] });
    expect(() => doc.check()).not.toThrow();
  });
});

describe("Markdown", () => {
  const markdown = new MarkdownManager({ extensions: coreExtensions(registry) });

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
