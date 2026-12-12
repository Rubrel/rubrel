import { Schema } from "@tiptap/pm/model";
import { describe, expect, it } from "vitest";
import { ANCHOR, anchorProblem, anchorTaken, MAX_CLASSES, parseClasses } from "./advanced-rules";

// Spec: ADR-0042 (docs/specs/Block-styles.md section 4: anchors and classes).
describe("anchors", () => {
  it("accepts a lowercase slug of up to 60 characters", () => {
    for (const ok of ["intro", "a", "section-2", "a".repeat(60)]) expect(ANCHOR.test(ok)).toBe(true);
    for (const bad of ["2fast", "Intro", "has space", "a_b", "-x", "a".repeat(61), ""]) {
      expect(ANCHOR.test(bad)).toBe(false);
    }
  });

  it("explains an invalid or taken anchor, and allows an empty one", () => {
    expect(anchorProblem("", false)).toBeNull();
    expect(anchorProblem("intro", false)).toBeNull();
    expect(anchorProblem("Intro", false)).toMatch(/lowercase/i);
    expect(anchorProblem("intro", true)).toMatch(/already uses/i);
  });

  it("finds an anchor used by another block only", () => {
    const schema = new Schema({
      nodes: {
        doc: { content: "block+" },
        text: { group: "inline" },
        block: { group: "block", attrs: { anchor: { default: null } }, content: "inline*" },
      },
    });
    const doc = schema.nodeFromJSON({
      type: "doc",
      content: [
        { type: "block", attrs: { anchor: "one" } },
        { type: "block", attrs: { anchor: "two" } },
      ],
    });
    // The first block sits at position 0, the second right after it.
    const second = doc.child(0).nodeSize;
    expect(anchorTaken(doc, "one", second)).toBe(true);
    expect(anchorTaken(doc, "one", 0)).toBe(false);
    expect(anchorTaken(doc, "three", 0)).toBe(false);
  });
});

describe("additional classes", () => {
  it("normalises spaces and repeats", () => {
    expect(parseClasses("  promo   cta promo ")).toEqual({ classes: "promo cta", problem: null });
    expect(parseClasses("")).toEqual({ classes: "", problem: null });
  });

  it("refuses a bad name, a reserved prefix and more than the maximum", () => {
    expect(parseClasses("Promo").problem).toMatch(/not a valid class/);
    expect(parseClasses("ok rubrel-md-padding").problem).toMatch(/rubrel-md-padding/);
    expect(parseClasses("a b c d e").problem).toContain(String(MAX_CLASSES));
  });
});
