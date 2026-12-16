import { describe, expect, it } from "vitest";
import type { StylesRuntime } from "./canvas-styles";
import { applyClasses } from "./preview-classes";

// Spec: ADR-0048 (a pattern preview shows the blocks' styles, as the canvas does).
const styles = {
  config: {},
  resolve: (_config: unknown, block: string, attrs: Record<string, unknown>) =>
    attrs.variant ? [`rubrel-style-${String(attrs.variant)}`] : [`styled-${block}`],
} as unknown as StylesRuntime;

// The little of the DOM the function reads.
const element = (dataset: Record<string, string>, extra: object = {}) => {
  const added: string[] = [];
  return {
    dataset,
    added,
    classList: { add: (...names: string[]) => added.push(...names) },
    closest: () => null,
    ...extra,
  };
};

describe("pattern preview classes", () => {
  it("adds them to the theme's components and to the editor's own blocks", () => {
    const hero = element({});
    const box = element({ render: "hero", attrs: '{"variant":"ink"}' }, { firstElementChild: hero });
    const section = element({ block: "section" });
    const heading = element({ variant: "big" }, { tagName: "H2" });
    const root = {
      querySelectorAll: (selector: string) => (selector === "[data-render]" ? [box] : [section, heading]),
    };
    applyClasses(root as unknown as HTMLElement, styles);
    expect(hero.added).toEqual(["rubrel-block-hero", "rubrel-style-ink"]);
    expect(section.added).toEqual(["rubrel-block-section", "styled-section"]);
    expect(heading.added).toEqual(["rubrel-block-heading", "rubrel-style-big"]);
  });
});
