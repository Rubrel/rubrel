import { describe, expect, it } from "vitest";
import { pastePatch } from "./style-actions";
import type { Feature } from "./styles/supports";

// Spec: ADR-0042 (docs/specs/Block-styles.md section 8): what a paste keeps and what it leaves out.
const supports = (...features: Feature[] | string[]) => new Set(features) as ReadonlySet<Feature>;
const copied = {
  type: "group",
  style: { spacing: { padding: { top: { base: "space-4", md: "2rem" } } }, shadow: "soft" },
  variant: "ink",
  className: "promo",
};

describe("pastePatch", () => {
  it("keeps what the target supports and counts the rest", () => {
    const { patch, skipped } = pastePatch(
      copied,
      { type: "group", supports: supports("spacing.padding.top", "className") },
      true,
    );
    expect(patch.style).toEqual({ spacing: { padding: { top: { base: "space-4", md: "2rem" } } } });
    expect(patch.variant).toBe("ink");
    expect(patch.className).toBe("promo");
    expect(skipped).toBe(1);
  });

  it("leaves custom values and classes out without styles.manage", () => {
    const { patch, skipped } = pastePatch(
      copied,
      { type: "group", supports: supports("spacing.padding.top", "className") },
      false,
    );
    expect(patch.style).toEqual({ spacing: { padding: { top: "space-4" } } });
    expect("className" in patch).toBe(false);
    expect(skipped).toBe(3);
  });

  it("drops the block style on another block type, and clears an empty paste", () => {
    const other = pastePatch(copied, { type: "hero", supports: supports("shadow") }, true);
    expect(other.patch.variant).toBeNull();
    expect(other.skipped).toBe(4);
    const none = pastePatch(
      { type: "group", style: null, variant: null, className: null },
      { type: "group", supports: supports() },
      true,
    );
    expect(none.patch.style).toBeNull();
    expect(none.skipped).toBe(0);
  });
});
