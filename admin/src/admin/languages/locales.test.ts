import { describe, expect, it, vi } from "vitest";
import { allOf, isMultilingual, languageName, languageTag, versionOf } from "./locales";

// Spec: F-I18N-01, ADR 0091.

describe("languages", () => {
  it("lists the default language first", () => {
    expect(allOf({ default: "en", others: ["fr"] })).toEqual(["en", "fr"]);
    expect(isMultilingual({ default: "en", others: [] })).toBe(false);
    expect(isMultilingual(undefined)).toBe(false);
  });

  it("names a language with its tag, and shows an unknown one as it is", () => {
    expect(languageName("fr")).toBe("French (fr)");
    expect(languageName("zz")).toBe("zz");
    expect(languageName("not a tag")).toBe("not a tag");
  });

  it("tells versions apart only when they are in several languages", () => {
    expect(languageTag([{ locale: "en" }, { locale: "en" }])({ locale: "en" })).toBe("");
    expect(languageTag([{ locale: "en" }, { locale: "fr" }])({ locale: "fr" })).toBe(", fr");
  });

  it("shows the version asked for, else the default one, and asks nothing when there is one", async () => {
    const asked = vi.fn(async () => Response.json({ default: "en", others: ["fr"] }));
    vi.stubGlobal("fetch", asked);
    const entries = [
      { id: "b", locale: "fr" },
      { id: "a", locale: "en" },
    ];
    expect(await versionOf(entries.slice(0, 1))).toEqual(entries[0]);
    expect(asked).not.toHaveBeenCalled();
    expect(await versionOf(entries)).toEqual(entries[1]);
    expect(await versionOf(entries, "b")).toEqual(entries[0]);
    expect(await versionOf(entries, "gone")).toEqual(entries[0]);
    vi.unstubAllGlobals();
  });
});
