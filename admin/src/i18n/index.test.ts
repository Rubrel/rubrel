import { afterEach, describe, expect, it } from "vitest";
import { en } from "./en";
import { setCatalog, t } from "./index";

describe("t", () => {
  afterEach(() => setCatalog(en));

  it("returns the English message by default", () => {
    expect(t("editor.label")).toBe("Content");
  });

  it("fills placeholders and leaves unknown ones visible", () => {
    setCatalog({ ...en, "editor.label": "{count} blocks in {missing}" });
    expect(t("editor.label", { count: 3 })).toBe("3 blocks in {missing}");
  });
});
