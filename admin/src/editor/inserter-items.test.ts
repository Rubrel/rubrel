import { describe, expect, it } from "vitest";
import { registerDemoTheme } from "../demo-theme";
import { blockGroups, filterPatterns, patternGroups } from "./inserter-items";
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
