import { describe, expect, it } from "vitest";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { contentExpression } from "./nodes";
import { assertResolvable, createBlockRegistry, createEmptyBlockRegistry, newBlock } from "./registry";
import { parseBlockSchema, type BlockSchema } from "./schema";

// Spec: ADR-0037 (block registry generated from JSON Schema).
const block = (name: string, meta: Partial<BlockSchema["x-rubrel"]> = {}, extra: object = {}): unknown => ({
  $id: `urn:test:${name}`,
  title: name,
  type: "object",
  additionalProperties: false,
  properties: {},
  "x-rubrel": { name, category: "layout", ...meta },
  ...extra,
});

describe("parseBlockSchema", () => {
  it("accepts the demo hero block", () => {
    expect(parseBlockSchema(hero)["x-rubrel"].name).toBe("hero");
  });

  it.each([
    ["a non-object", 42, "must be an object"],
    ["a missing title", block("a", {}, { title: "" }), "title is required"],
    ["a bad name", block("Bad-name"), "camelCase"],
    ["open properties", block("a", {}, { additionalProperties: true }), "additionalProperties"],
    ["an unsupported type", block("a", {}, { properties: { x: { type: "array" } } }), "unsupported type"],
    ["an unsupported keyword", block("a", {}, { properties: { x: { type: "string", oneOf: [] } } }), "oneOf"],
    [
      "titles of a prop with no enum",
      block("a", {}, { properties: { x: { type: "string", "x-rubrel-titles": { a: "A" } } } }),
      "x-rubrel-titles",
    ],
    [
      "titles that are not texts",
      block("a", {}, { properties: { x: { type: "string", enum: ["a"], "x-rubrel-titles": { a: 1 } } } }),
      "x-rubrel-titles",
    ],
    [
      "an empty group",
      block("a", {}, { properties: { x: { type: "string", "x-rubrel-group": "" } } }),
      "x-rubrel-group",
    ],
    ["an undeclared required prop", block("a", {}, { required: ["x"] }), "not declared"],
  ])("rejects %s", (_case, raw, message) => {
    expect(() => parseBlockSchema(raw)).toThrow(message);
  });
});

describe("registry", () => {
  it("refuses core node names and duplicates", () => {
    const registry = createEmptyBlockRegistry();
    expect(() => registry.register(block("paragraph"))).toThrow("already taken");
    registry.register(block("hero"));
    expect(() => registry.register(block("hero"))).toThrow("already taken");
  });

  it("refuses references to unknown blocks", () => {
    const registry = createEmptyBlockRegistry();
    registry.register(block("columns", { content: { only: ["column"], min: 2 } }));
    expect(() => assertResolvable(registry)).toThrow('unknown block "column"');
  });

  it("builds new containers with their minimum children", () => {
    const registry = createEmptyBlockRegistry();
    const columns = registry.register(block("columns", { content: { only: ["column"], min: 2, max: 4 } }));
    registry.register(block("column", { content: "blocks", parent: "columns" }));
    expect(newBlock(registry, columns)).toEqual({
      type: "columns",
      attrs: {},
      content: [
        { type: "column", attrs: {}, content: [{ type: "paragraph" }] },
        { type: "column", attrs: {}, content: [{ type: "paragraph" }] },
      ],
    });
  });
});

describe("core layout blocks", () => {
  it("are registered by default and resolve", () => {
    const registry = createBlockRegistry();
    expect(registry.list().map((schema) => schema["x-rubrel"].name)).toEqual([
      "section",
      "group",
      "columns",
      "column",
      "table",
      "buttons",
      "button",
      "details",
      "callout",
      "spacer",
    ]);
    expect(() => assertResolvable(registry)).not.toThrow();
  });
});

describe("contentExpression", () => {
  it.each([
    [{}, undefined],
    [{ content: "blocks" }, "block+"],
    [{ content: { only: ["column"], min: 2, max: 4 } }, "column{2,4}"],
    [{ content: { only: ["a", "b"] } }, "(a | b){1,}"],
  ] as const)("maps %j to %j", (meta, expected) => {
    expect(contentExpression(parseBlockSchema(block("x", meta as Partial<BlockSchema["x-rubrel"]>)))).toBe(
      expected,
    );
  });
});
