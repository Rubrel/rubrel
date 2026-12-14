import { describe, expect, it } from "vitest";
import corpus from "../../../../testdata/styles/resolve.json";
import stylesFile from "../../../../themes/demo/styles.json";
import { parseStylesConfig } from "./config";
import { resolveClasses } from "./resolve";
import { valueAt } from "./style";

// Spec: ADR-0042. The cases are shared with the Go view builder (milestone 11): same input, same
// class list.
const config = parseStylesConfig(stylesFile);

describe("resolveClasses on testdata/styles/resolve.json", () => {
  for (const item of corpus.cases) {
    it(item.name, () => {
      expect(resolveClasses(config, item.block, item.attrs)).toEqual(item.classes);
    });
  }
});

// The canvas form (section 4, "Editing per breakpoint"): the value in force at the active breakpoint
// as one base class.
describe("resolveClasses at a breakpoint", () => {
  const style = {
    spacing: { padding: { top: { base: "space-2", md: "space-6" } } },
    color: { background: "ink" },
  };
  const at = (breakpoint: string) => resolveClasses(config, "group", { style }, breakpoint);

  it("uses the base value at All sizes", () => {
    expect(at("base")).toEqual(["rubrel-padding-top-space-2", "rubrel-bg-ink"]);
  });

  it("flattens the value of the nearest key at or below the breakpoint", () => {
    expect(at("md")).toEqual(["rubrel-padding-top-space-6", "rubrel-bg-ink"]);
    // lg has no key of its own: it inherits md.
    expect(at("lg")).toEqual(["rubrel-padding-top-space-6", "rubrel-bg-ink"]);
  });

  it("never writes a breakpoint class", () => {
    expect(at("md").some((name) => name.includes("-md-"))).toBe(false);
  });
});

describe("valueAt", () => {
  const order = ["base", "md", "lg"];
  it("reports the value and where it comes from", () => {
    expect(valueAt({ base: "a", lg: "c" }, order, "md")).toEqual({ value: "a", origin: "base" });
    expect(valueAt({ base: "a", lg: "c" }, order, "lg")).toEqual({ value: "c", origin: "lg" });
    expect(valueAt({ md: "b" }, order, "base")).toBeNull();
    expect(valueAt(undefined, order, "md")).toBeNull();
  });
});

describe("renames", () => {
  const renamed = {
    ...config,
    renamed: { breakpoints: { tablet: "md" }, tokens: { "space-04": "space-4" } },
  };
  it("applies renamed breakpoints and tokens when resolving", () => {
    const style = { spacing: { padding: { top: { base: "space-04", tablet: "space-6" } } } };
    expect(resolveClasses(renamed, "group", { style })).toEqual([
      "rubrel-padding-top-space-4",
      "rubrel-md-padding-top-space-6",
    ]);
  });
});
