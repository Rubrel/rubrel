import { describe, expect, it } from "vitest";
import { registerDemoTheme } from "../demo-theme";
import { blockGroups, filterPatterns, gridMove, patternGroups } from "./inserter-items";
import { createBlockRegistry } from "./registry";
import { slashItems } from "./slash-menu";

// Spec: ADR-0037 (one source of insertable items for the `/` menu, the inserter and the appender).
describe("inserter items", () => {
  const registry = createBlockRegistry();
  registerDemoTheme(registry);
  const items = slashItems(registry);

  it("leaves out hidden blocks and blocks that need a parent", () => {
    expect(items.map((item) => item.id)).not.toContain("column");
    expect(items.map((item) => item.id)).toEqual(expect.arrayContaining(["section", "columns", "hero"]));
  });

  it("gives every item its category: core text blocks, the divider as layout, schemas their own", () => {
    const category = (id: string) => items.find((item) => item.id === id)?.category;
    expect([category("heading2"), category("horizontalRule"), category("columns"), category("hero")]).toEqual(
      ["text", "layout", "layout", "theme"],
    );
  });

  it("groups blocks by category in a fixed order, without empty groups", () => {
    const groups = blockGroups(items);
    expect(groups.map((group) => group.label)).toEqual(["Text", "Layout", "Theme"]);
    expect(groups.flatMap((group) => group.items)).toHaveLength(items.length);
  });

  it("groups patterns by their theme category and filters them", () => {
    const patterns = registry.patterns();
    expect(patternGroups(patterns).map((group) => group.label)).toEqual(
      expect.arrayContaining(["Banners", "Features", "Calls to action"]),
    );
    expect(filterPatterns(patterns, "CALL").map((pattern) => pattern.name)).toEqual(["demo/call-to-action"]);
    expect(filterPatterns(patterns, "side by side").map((pattern) => pattern.name)).toEqual([
      "demo/two-column-feature",
    ]);
    expect(filterPatterns(patterns, "")).toHaveLength(patterns.length);
  });
});

// Spec: ADR-0048 (the tiles are a grid: the arrows move by rows and columns, across the categories).
describe("grid moves", () => {
  // Two categories of five and two tiles, three columns: rows 0-2, 3-4, then 5-6.
  const move = (index: number, key: string) => gridMove([5, 2], index, key, 3);

  it("goes up and down by rows, keeping the column where the row has it", () => {
    expect([move(0, "ArrowDown"), move(2, "ArrowDown"), move(4, "ArrowDown")]).toEqual([3, 4, 6]);
    expect([move(6, "ArrowUp"), move(3, "ArrowUp")]).toEqual([4, 0]);
  });

  it("goes left and right one tile at a time", () => {
    expect([move(2, "ArrowRight"), move(5, "ArrowLeft")]).toEqual([3, 4]);
  });

  it("wraps at both ends", () => {
    expect([move(6, "ArrowDown"), move(0, "ArrowUp"), move(0, "ArrowLeft")]).toEqual([0, 6, 6]);
  });
});
