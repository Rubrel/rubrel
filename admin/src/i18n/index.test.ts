import { afterEach, describe, expect, it } from "vitest";
import { en } from "./en";
import { plural, setCatalog, t } from "./index";

describe("t", () => {
  afterEach(() => setCatalog(en));

  it("returns the English message by default", () => {
    expect(t("editor.label")).toBe("Content");
  });

  it("fills placeholders and leaves unknown ones visible", () => {
    setCatalog({ ...en, "editor.label": "{count} blocks in {missing}" });
    expect(t("editor.label", { count: 3 })).toBe("3 blocks in {missing}");
  });

  it("chooses the plural form of the catalog's language", () => {
    expect(plural("editor.range.count", 1)).toBe("1 block");
    expect(plural("editor.range.count", 3)).toBe("3 blocks");
    // Polish has a "few" form; a category without a key falls back to "other".
    setCatalog({ ...en, "editor.range.count.one": "{count} blok" }, "pl");
    expect(plural("editor.range.count", 1)).toBe("1 blok");
    expect(plural("editor.range.count", 3)).toBe("3 blocks");
  });
});
