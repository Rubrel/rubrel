import { getSchema } from "@tiptap/core";
import { describe, expect, it } from "vitest";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { registerDemoTheme } from "../demo-theme";
import { coreExtensions } from "./extensions";
import { createBlockRegistry } from "./registry";
import type { BlockDocument } from "./types";

// Spec: ADR-0037 (patterns supplied by the theme, validated against the block registry).
const p = (text: string): BlockDocument => ({ type: "paragraph", content: [{ type: "text", text }] });
const pattern = (content: unknown, extra: Record<string, unknown> = {}) => ({
  name: "test/pattern",
  title: "Pattern",
  category: "Tests",
  content,
  ...extra,
});

function registry() {
  const blocks = createBlockRegistry();
  blocks.register(hero);
  return blocks;
}

describe("demo theme patterns", () => {
  const blocks = createBlockRegistry();
  registerDemoTheme(blocks);

  it("registers the three demo patterns", () => {
    expect(blocks.patterns().map((item) => item.name)).toEqual(
      expect.arrayContaining(["demo/hero-with-text", "demo/two-column-feature", "demo/call-to-action"]),
    );
    expect(blocks.patterns()).toHaveLength(3);
  });

  it("only holds content the editor schema accepts", () => {
    const schema = getSchema(coreExtensions(blocks));
    for (const item of blocks.patterns()) {
      expect(
        () => schema.nodeFromJSON({ type: "doc", content: item.content }).check(),
        item.name,
      ).not.toThrow();
    }
  });
});

describe("pattern registration", () => {
  it("accepts a pattern of core and theme blocks", () => {
    const blocks = registry();
    const registered = blocks.registerPattern(
      pattern([{ type: "hero", attrs: { variant: "ink" } }, p("Text")]),
    );
    expect(registered.title).toBe("Pattern");
    expect(blocks.patterns()).toEqual([registered]);
  });

  it.each([
    ["an unknown block type", pattern([{ type: "carousel" }]), 'unknown block type "carousel"'],
    [
      "a block outside its parent",
      pattern([{ type: "column", content: [p("x")] }]),
      'can only be placed in "columns"',
    ],
    [
      "a value outside the enum",
      pattern([
        {
          type: "columns",
          content: [
            { type: "column", attrs: { width: "9/9" }, content: [p("x")] },
            { type: "column", content: [p("y")] },
          ],
        },
      ]),
      'invalid "width"',
    ],
    ["an undeclared prop", pattern([{ type: "hero", attrs: { color: "red" } }]), 'invalid "color"'],
    [
      "a string too long",
      pattern([{ type: "hero", attrs: { headline: "x".repeat(121) } }]),
      'invalid "headline"',
    ],
    [
      "an unsafe prop URL",
      pattern([{ type: "hero", attrs: { ctaUrl: "javascript:alert(1)" } }]),
      'invalid "ctaUrl"',
    ],
    [
      "a style attribute of the wrong type",
      pattern([{ type: "section", attrs: { style: "space-4" }, content: [p("x")] }]),
      'invalid "style"',
    ],
    [
      "too few children",
      pattern([{ type: "columns", content: [{ type: "column", content: [p("x")] }] }]),
      "content its schema",
    ],
    [
      "a child of the wrong type",
      pattern([{ type: "columns", content: [p("a"), p("b")] }]),
      "content its schema",
    ],
    ["children in a leaf block", pattern([{ type: "hero", content: [p("x")] }]), "content its schema"],
    ["an empty container", pattern([{ type: "section", content: [] }]), "content its schema"],
    [
      "an unsafe link",
      pattern([
        {
          type: "paragraph",
          content: [{ type: "text", text: "x", marks: [{ type: "link", attrs: { href: "javascript:x" } }] }],
        },
      ]),
      "unsafe URL",
    ],
    ["a block without type", pattern([{ attrs: {} }]), 'needs a "type"'],
    ["no content", pattern([]), "non-empty array"],
    ["no title", pattern([p("x")], { title: "" }), "title is required"],
    ["no category", pattern([p("x")], { category: undefined }), "category is required"],
    ["a malformed name", pattern([p("x")], { name: "Pattern" }), "namespace/slug"],
  ])("rejects %s with a clear error", (_, raw, message) => {
    expect(() => registry().registerPattern(raw)).toThrow(message);
  });

  it("names the pattern in the error", () => {
    expect(() => registry().registerPattern(pattern([{ type: "carousel" }]))).toThrow(
      /^pattern test\/pattern: /,
    );
  });

  it("rejects a second pattern with the same name", () => {
    const blocks = registry();
    blocks.registerPattern(pattern([p("x")]));
    expect(() => blocks.registerPattern(pattern([p("y")]))).toThrow("name is already taken");
  });

  it("ignores block ids, which insertion replaces", () => {
    expect(() => registry().registerPattern(pattern([{ type: "hero", attrs: { id: "abc" } }]))).not.toThrow();
  });
});
