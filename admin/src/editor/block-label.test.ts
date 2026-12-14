import { describe, expect, it } from "vitest";
import { registerDemoTheme } from "../demo-theme";
import { blockIcon } from "./block-label";
import { ICON_SET } from "./icon-set";
import { createBlockRegistry, createEmptyBlockRegistry } from "./registry";
import { slashItems } from "./slash-menu";

// Spec: ADR-0048 (a block's icon: declared by its schema, a Lucide name of a curated set).
const registry = createBlockRegistry();
registerDemoTheme(registry);

const schema = (icon?: unknown) => ({
  $id: "urn:test:note",
  title: "Note",
  type: "object",
  additionalProperties: false,
  "x-rubrel": { name: "note", category: "text", ...(icon === undefined ? {} : { icon }) },
});

describe("block icons", () => {
  it("takes the schema's icon, a core one for text blocks, and the heading's level", () => {
    expect(blockIcon("hero", registry)).toBe("panel-top");
    expect(blockIcon("paragraph", registry)).toBe("pilcrow");
    expect(blockIcon("heading", registry, 3)).toBe("heading-3");
  });

  it("falls back to a box when nothing declares one", () => {
    const bare = createEmptyBlockRegistry();
    bare.register(schema());
    expect(blockIcon("note", bare)).toBe("box");
    expect(blockIcon("unknown", bare)).toBe("box");
  });

  it("rejects a value that is not a Lucide name", () => {
    for (const icon of ["Panel Top", "<svg>", "", 3])
      expect(() => createEmptyBlockRegistry().register(schema(icon))).toThrow(/x-rubrel\.icon/);
  });

  it("has every icon the core and demo blocks use", () => {
    const names = slashItems(registry).map((item) => item.icon);
    expect(names.filter((name) => !(name in ICON_SET))).toEqual([]);
    expect(names).not.toContain("box");
  });
});
