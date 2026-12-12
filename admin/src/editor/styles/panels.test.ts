import { describe, expect, it } from "vitest";
import { stylePanelsFor, tabForKey } from "./panels";
import { parseSupports } from "./supports";

// Spec: ADR-0042 (docs/specs/Block-styles.md section 8, inspector layout).
const TABS = [{ id: "settings" }, { id: "styles" }] as const;

describe("tabForKey", () => {
  it("moves with the arrows, wrapping, and to the ends with Home and End", () => {
    expect(tabForKey(TABS, "settings", "ArrowRight")).toBe("styles");
    expect(tabForKey(TABS, "styles", "ArrowRight")).toBe("settings");
    expect(tabForKey(TABS, "settings", "ArrowLeft")).toBe("styles");
    expect(tabForKey(TABS, "styles", "Home")).toBe("settings");
    expect(tabForKey(TABS, "settings", "End")).toBe("styles");
    expect(tabForKey(TABS, "settings", "Enter")).toBeUndefined();
  });
});

describe("stylePanelsFor", () => {
  const dimensions = { id: "dimensions", features: ["spacing.padding.top", "dimensions.minHeight"] as const };
  it("keeps the panels editing a supported feature", () => {
    expect(stylePanelsFor(parseSupports({ spacing: true }), [dimensions])).toEqual([dimensions]);
    expect(stylePanelsFor(parseSupports({ anchor: true }), [dimensions])).toEqual([]);
  });
  it("shows Dimensions for the spacing, dimension and alignment features, and nothing else", () => {
    expect(stylePanelsFor(parseSupports({ spacing: true })).map((panel) => panel.id)).toEqual(["dimensions"]);
    expect(stylePanelsFor(parseSupports({ align: ["wide"] })).map((panel) => panel.id)).toEqual([
      "dimensions",
    ]);
    expect(stylePanelsFor(parseSupports({ color: true, typography: true })).map((panel) => panel.id)).toEqual(
      ["colour", "typography"],
    );
    expect(stylePanelsFor(parseSupports({ border: true, shadow: true })).map((panel) => panel.id)).toEqual([
      "border",
      "shadow",
    ]);
    expect(stylePanelsFor(parseSupports({ anchor: true }))).toEqual([]);
  });
});
