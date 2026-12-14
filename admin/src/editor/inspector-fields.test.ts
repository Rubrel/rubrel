import { createBlockRegistry } from "./registry";
import { registerDemoTheme } from "../demo-theme";
import { getSchema } from "@tiptap/core";
import { EditorState, NodeSelection, TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { coreExtensions } from "./extensions";
import { fieldsFor, selectedBlock, valueFrom, hasSettings } from "./inspector-fields";
import { createEmptyBlockRegistry } from "./registry";
import { parseBlockSchema } from "./schema";

// Spec: ADR-0037 (inspector form generated from the block's JSON Schema).
const registry = createEmptyBlockRegistry();
const heroSchema = registry.register(hero);
registry.register({
  $id: "urn:test:group",
  title: "Group",
  type: "object",
  additionalProperties: false,
  properties: { padding: { type: "integer", title: "Padding", minimum: 0 } },
  "x-rubrel": { name: "group", category: "layout", content: "blocks" },
});

describe("fieldsFor", () => {
  it("maps each property to a control", () => {
    expect(fieldsFor(heroSchema).map((field) => [field.key, field.control, field.required])).toEqual([
      ["headline", "text", true],
      ["intro", "rich", false],
      ["ctaLabel", "text", false],
      ["ctaUrl", "url", false],
      ["fullWidth", "checkbox", false],
    ]);
  });

  it("uses the schema title and description as label and help", () => {
    const intro = fieldsFor(heroSchema)[1];
    expect(intro).toMatchObject({ label: "Introduction", help: "One or two sentences under the headline." });
  });
});

describe("valueFrom", () => {
  const schema = parseBlockSchema({
    $id: "urn:test:v",
    title: "V",
    type: "object",
    additionalProperties: false,
    properties: {
      n: { type: "integer" },
      b: { type: "boolean" },
      e: { type: "number", enum: [1, 2] },
      s: { type: "string" },
    },
    "x-rubrel": { name: "v", category: "layout" },
  });
  const p = schema.properties ?? {};

  it.each([
    ["n", "12", 12],
    ["n", "", null],
    ["n", "abc", null],
    ["b", true, true],
    ["e", "2", 2],
    ["s", "text", "text"],
  ] as const)("converts %s=%j to %j", (key, raw, expected) => {
    const property = p[key];
    expect(property).toBeDefined();
    if (property) expect(valueFrom(property, raw)).toBe(expected);
  });
});

describe("selectedBlock", () => {
  const schema = getSchema(coreExtensions(registry));
  const doc = schema.nodeFromJSON({
    type: "doc",
    content: [
      { type: "paragraph", content: [{ type: "text", text: "Intro" }] },
      { type: "hero", attrs: { headline: "Hi" } },
      {
        type: "group",
        attrs: { padding: 2 },
        content: [{ type: "paragraph", content: [{ type: "text", text: "In" }] }],
      },
    ],
  });

  it("returns the selected leaf block", () => {
    const state = EditorState.create({ doc, selection: NodeSelection.create(doc, 7) });
    expect(selectedBlock(state, registry)).toMatchObject({ pos: 7, attrs: { headline: "Hi" } });
  });

  it("returns the block around the cursor, with its registered parent", () => {
    const state = EditorState.create({ doc, selection: TextSelection.create(doc, 10) });
    const selected = selectedBlock(state, registry);
    expect(selected).toMatchObject({ type: "paragraph", schema: null });
    expect(selected?.parent?.schema["x-rubrel"].name).toBe("group");
  });

  it("returns a top-level core block without parent", () => {
    const state = EditorState.create({ doc, selection: TextSelection.create(doc, 2) });
    expect(selectedBlock(state, registry)).toMatchObject({ type: "paragraph", schema: null, parent: null });
  });
});

// Spec: ADR-0048 (the inspector shows tabs only to a block with settings of its own).
describe("settings of its own", () => {
  const blocks = createBlockRegistry();
  registerDemoTheme(blocks);
  const has = (name: string, rendered = false) => hasSettings(blocks.get(name) ?? null, rendered);

  it("counts fields, a number of children and tables", () => {
    expect([has("columns"), has("table"), has("spacer"), has("hero", true)]).toEqual([
      true,
      true,
      true,
      true,
    ]);
  });

  it("finds none for text blocks and plain containers", () => {
    expect([has("paragraph"), has("group"), has("section")]).toEqual([false, false, false]);
  });
});
