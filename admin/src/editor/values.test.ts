import { describe, expect, it } from "vitest";
import { humanize, tokenLabels } from "./values";

// Spec: ADR-0048: the inspector shows stored values in words, never as raw token strings.
const scale = (...names: string[]) => names.map((name) => ({ name }));

describe("values in words", () => {
  it("reads enum values as words and leaves fractions alone", () => {
    expect([humanize("space-between"), humanize("auto"), humanize("1/2"), humanize(3)]).toEqual([
      "Space between",
      "Auto",
      "1/2",
      "3",
    ]);
  });

  it("names numbered steps by their place, XS to 2XL", () => {
    expect(tokenLabels(scale("space-2", "space-4", "space-6", "space-7", "space-8", "space-9"))).toEqual([
      "XS",
      "S",
      "M",
      "L",
      "XL",
      "2XL",
    ]);
    expect(tokenLabels(scale("space-2", "space-4", "space-6"))).toEqual(["S", "M", "L"]);
  });

  it("keeps size names, words and the theme's titles", () => {
    expect(tokenLabels(scale("sm", "md", "lg", "xl"))).toEqual(["S", "M", "L", "XL"]);
    expect(tokenLabels(scale("tight", "normal"))).toEqual(["Tight", "Normal"]);
    expect(tokenLabels([{ name: "space-2", title: "Snug" }])).toEqual(["Snug"]);
    expect(tokenLabels(scale("sm"))).toEqual(["Small"]);
  });
});
