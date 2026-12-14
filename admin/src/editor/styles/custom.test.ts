import { describe, expect, it } from "vitest";
import corpus from "../../../../testdata/styles/custom.json";
import stylesFile from "../../../../themes/demo/styles.json";
import { parseStylesConfig } from "./config";
import { customProblem, customRule } from "./custom";
import { resolveClasses } from "./resolve";
import type { Feature } from "./supports";

// Spec: ADR-0042 (custom values). The twin of core/styles custom.go, on the corpus Go generates from.
const config = parseStylesConfig(stylesFile);

describe("customRule on testdata/styles/custom.json", () => {
  for (const tc of corpus) {
    it(`${tc.feature} ${tc.breakpoint} ${tc.value} media=${tc.media}`, () => {
      const got = customRule(config, tc.feature as Feature, tc.breakpoint, tc.value, tc.media);
      expect(got?.class ?? "").toBe(tc.class);
      expect(got?.css ?? "").toBe(tc.css);
    });
  }
});

describe("customProblem", () => {
  it("names why a value is refused", () => {
    expect(customProblem(config, "dimensions.minHeight", "20rem")).toBeNull();
    expect(customProblem(config, "dimensions.minHeight", "calc(1px)")).toBe("format");
    expect(customProblem(config, "dimensions.minHeight", "space-4")).toBe("format");
    expect(customProblem(config, "dimensions.minHeight", "#fff")).toBe("kind");
    expect(customProblem(config, "spacing.padding.top", "2rem")).toBe("off");
    expect(customProblem(config, "dimensions.minHeight", "200rem")).toBe("max");
    expect(customProblem(config, "dimensions.minHeight", "50%")).toBeNull();
  });
});

describe("resolveClasses with custom values", () => {
  it("renders an allowed custom value as a class and hands its rule to the sink", () => {
    const sink = new Map<string, string>();
    const classes = resolveClasses(
      config,
      "group",
      { style: { dimensions: { minHeight: "20rem" }, spacing: { padding: { top: "2rem" } } } },
      "base",
      sink,
    );
    expect(classes).toEqual(["rubrel-c-b6be2790"]);
    expect([...sink.values()]).toEqual(["@layer rubrel.custom{.rubrel-c-b6be2790{min-block-size:20rem}}"]);
  });
});
