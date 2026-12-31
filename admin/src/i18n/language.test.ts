import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en } from "./en";
import { speakFrench } from "./fr";
import { format, locale, localizeSchema, setCatalog, t } from ".";
import { choose, loadLanguage, preferred } from "./language";

// Spec: F-I18N-01, ADR 0036, 0103: which language the admin speaks.

const stored = new Map<string, string>();
const page = { documentElement: { lang: "en" } };

beforeEach(() => {
  stored.clear();
  page.documentElement.lang = "en";
  vi.stubGlobal("document", page);
  vi.stubGlobal("localStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => stored.set(key, value),
  });
});

afterEach(() => {
  setCatalog(en);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("the language of the interface", () => {
  const browser = (...tags: string[]) => vi.spyOn(navigator, "languages", "get").mockReturnValue(tags);

  it("is the one chosen, else the browser's first known one, else English", () => {
    browser("de-DE", "fr-CA", "en");
    expect(preferred()).toBe("fr");
    choose("en");
    expect(preferred()).toBe("en");
    stored.set("rubrel:language", "xx");
    expect(preferred()).toBe("fr");
    // Filipino is not Finnish, nor French.
    browser("fil", "fry");
    expect(preferred()).toBe("en");
  });

  it("does without a storage the browser refuses", () => {
    browser("fr");
    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("refused");
      },
    });
    expect(preferred()).toBe("fr");
  });

  it("loads French, its dates and the page's language", async () => {
    browser("fr-CA");
    await loadLanguage();
    expect(page.documentElement.lang).toBe("fr");
    expect(locale).toBe("fr-CA");
    expect(t("editor.inspector.block")).toBe("Bloc");
    expect(format("Block")).toBe("Bloquer");
    expect(format("Not a message")).toBe("Not a message");
  });

  it("stays in English for an English reader", async () => {
    browser("en-GB", "fr");
    await loadLanguage();
    expect(page.documentElement.lang).toBe("en");
    expect(format("Block")).toBe("Block");
    expect(locale).toBe("en-GB");
  });

  it("translates a core schema and leaves its keys", () => {
    speakFrench("fr", {});
    const french = localizeSchema({
      title: "Table",
      properties: { title: { type: "string", title: "Width" } },
    });
    expect(french).toEqual({ title: "Tableau", properties: { title: { type: "string", title: "Largeur" } } });
  });
});
