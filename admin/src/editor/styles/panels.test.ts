import { describe, expect, it } from "vitest";
import { parseStylesConfig } from "./config";
import { hasStylesTab, tabForKey } from "./panels";
import stylesFile from "../../../../themes/demo/styles.json";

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

describe("hasStylesTab", () => {
  const config = parseStylesConfig(stylesFile);
  const schema = (supports?: unknown) => ({ "x-rubrel": { supports } });

  it("needs the theme's styles to be loaded", () => {
    expect(hasStylesTab(undefined, schema({ spacing: true }), "group")).toBe(false);
  });

  it("is on for a block that supports a style feature, and off for one that only has settings", () => {
    expect(hasStylesTab(config, schema({ spacing: true }), "group")).toBe(true);
    expect(hasStylesTab(config, schema({ shadow: true }), "group")).toBe(true);
    expect(hasStylesTab(config, schema({ anchor: true }), "group")).toBe(false);
    expect(hasStylesTab(config, schema(), "group")).toBe(false);
  });

  it("is on for a block the theme gives styles to, whatever it supports", () => {
    expect(hasStylesTab(config, schema(), "hero")).toBe(true);
  });
});
