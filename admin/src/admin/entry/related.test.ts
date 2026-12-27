import { afterEach, describe, expect, it, vi } from "vitest";
import { choicesOf, find, full, moved, put, stored, without } from "./related";

// Spec: F-RECH-03, ADR-0093: the choices an editor makes about related entries.

describe("the choices", () => {
  const choices = choicesOf({ pinned: ["a", "b", "c"] });

  it("reads what is stored, or nothing", () => {
    expect(choicesOf(undefined)).toEqual({ pinned: [], excluded: [] });
    expect(choices).toEqual({ pinned: ["a", "b", "c"], excluded: [] });
  });

  it("stores no empty list", () => {
    expect(stored(choices)).toEqual({ pinned: ["a", "b", "c"] });
    expect(stored(choicesOf({}))).toEqual({});
  });

  it("keeps an entry in one list", () => {
    expect(put(choices, "excluded", "b")).toEqual({ pinned: ["a", "c"], excluded: ["b"] });
    expect(without(put(choices, "excluded", "b"), "b")).toEqual({ pinned: ["a", "c"], excluded: [] });
  });

  it("moves a pinned entry by one", () => {
    expect(moved(choices, "b", -1).pinned).toEqual(["b", "a", "c"]);
    expect(moved(choices, "b", 1).pinned).toEqual(["a", "c", "b"]);
  });

  it("stops at the limits of the core's schema", () => {
    const twenty = Array.from({ length: 20 }, (_, i) => String(i));
    expect(full(choicesOf({ pinned: twenty.slice(1) }), "pinned")).toBe(false);
    expect(full(choicesOf({ pinned: twenty }), "pinned")).toBe(true);
  });
});

describe("what the server says", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("names pinned entries by the ID that was pinned, and hidden ones by their title or slug", async () => {
    const asked: string[] = [];
    vi.stubGlobal("fetch", async (url: string) => {
      asked.push(decodeURIComponent(url));
      const entries = url.includes("/related?")
        ? [
            { id: "fr", pinned_id: "en", title: "Bonjour", slug: "bonjour", reason: "pinned" },
            { id: "t", title: "", slug: "terms", reason: "terms" },
          ]
        : [
            { id: "h", slug: "hidden", data: { title: "Hidden" } },
            { id: "i", slug: "bare", data: {} },
          ];
      return new Response(JSON.stringify({ entries }), { headers: { "Content-Type": "application/json" } });
    });
    const found = await find("posts", "1", ["h", "i"], true);
    expect(found.names).toEqual({ en: "Bonjour", t: "terms", h: "Hidden", i: "bare" });
    expect(found.suggestions.map((e) => e.id)).toEqual(["t"]);
    expect(asked.some((url) => url.includes('"in":["h","i"]'))).toBe(true);
    await find("posts", "1", [], true);
    expect(asked).toHaveLength(3);
  });
});
