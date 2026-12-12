import { describe, expect, it } from "vitest";
import { AA_RATIO, contrastRatio, parseHex } from "./contrast";

// Spec: ADR-0042 (the Colour panel warns under 4.5:1).
describe("contrastRatio", () => {
  it("is 21 for black on white and 1 for a colour on itself", () => {
    expect(contrastRatio("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrastRatio("#336699", "#336699")).toBeCloseTo(1, 5);
  });

  it("does not depend on the order of the colours", () => {
    expect(contrastRatio("#1c1a17", "#fbf8f1")).toBe(contrastRatio("#fbf8f1", "#1c1a17"));
  });

  it("matches known WCAG values", () => {
    // #777777 on white is the textbook 4.48:1, just under AA; #767676 is the lightest grey that passes.
    expect(contrastRatio("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
    expect(contrastRatio("#777777", "#ffffff") ?? 0).toBeLessThan(AA_RATIO);
    expect(contrastRatio("#767676", "#ffffff") ?? 0).toBeGreaterThanOrEqual(AA_RATIO);
  });

  it("reads short and alpha hex, and gives no ratio for what is not hex", () => {
    expect(parseHex("#fff")).toEqual([255, 255, 255]);
    expect(parseHex("#000000ff")).toEqual([0, 0, 0]);
    expect(contrastRatio("red", "#ffffff")).toBeNull();
    expect(contrastRatio("#12345", "#ffffff")).toBeNull();
  });

  it("passes the demo theme's text on paper and warns for paper text on the soft tint", () => {
    expect(contrastRatio("#1c1a17", "#fbf8f1") ?? 0).toBeGreaterThan(AA_RATIO);
    expect(contrastRatio("#fbf8f1", "#f6e4dd") ?? 0).toBeLessThan(AA_RATIO);
  });
});
