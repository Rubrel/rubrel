import { describe, expect, it } from "vitest";
import group from "../../../../core/blocks/schemas/group.schema.json";
import section from "../../../../core/blocks/schemas/section.schema.json";
import { parseSupports, styleFeatures } from "./supports";

// Every block schema the editor ships: Go refuses a bad supports key at theme registration, and this
// test refuses it on the TypeScript side (the editor reads the same files without validating them, to
// keep the theme setup chunk within its budget).
const shipped = import.meta.glob<{ "x-rubrel": { name: string; supports?: unknown } }>(
  ["../../../../core/blocks/schemas/*.schema.json", "../../../../themes/demo/blocks/*.schema.json"],
  { eager: true, import: "default" },
);

// Spec: ADR-0042 (docs/specs/Block-styles.md section 1), the same cases as core/styles/style_test.go.
describe("parseSupports", () => {
  it("takes additional CSS classes only when a block declares nothing", () => {
    expect([...parseSupports(undefined)]).toEqual(["className"]);
    expect(styleFeatures(parseSupports(undefined))).toEqual([]);
  });

  it("reads true, lists and objects of sub-keys, in the inspector's order", () => {
    const supports = parseSupports({
      spacing: { margin: ["top", "bottom"], blockGap: true },
      dimensions: { minHeight: true },
      anchor: true,
      className: false,
    });
    expect([...supports]).toEqual([
      "spacing.margin.top",
      "spacing.margin.bottom",
      "spacing.blockGap",
      "dimensions.minHeight",
      "anchor",
    ]);
    expect(styleFeatures(supports)).not.toContain("anchor");
  });

  it("reads the core container schemas", () => {
    expect(parseSupports(group["x-rubrel"].supports)).toContain("spacing.padding.left");
    expect(parseSupports(section["x-rubrel"].supports)).toContain("align.full");
  });

  it("reads the supports of every shipped block schema", () => {
    expect(Object.keys(shipped).length).toBeGreaterThan(5);
    for (const [file, schema] of Object.entries(shipped)) {
      expect(() => parseSupports(schema["x-rubrel"].supports), file).not.toThrow();
    }
  });

  it("refuses unknown keys and malformed values", () => {
    expect(() => parseSupports({ glow: true })).toThrow('unknown style feature "glow"');
    expect(() => parseSupports({ spacing: { margin: ["middle"] } })).toThrow("spacing.margin.middle");
    expect(() => parseSupports({ spacing: 3 })).toThrow("spacing must be true, false, a list or an object");
    expect(() => parseSupports({ spacing: [3] })).toThrow("not a key");
  });
});
