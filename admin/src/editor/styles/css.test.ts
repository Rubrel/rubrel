/// <reference types="node" />
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import stylesFile from "../../../../themes/demo/styles.json";
import { parseStylesConfig } from "./config";
import { generateCss } from "./css";

// Spec: ADR-0042, ADR-0043. The canvas writes its stylesheet from styles.json with this code; the
// published page links the file core/styles generates. They must be the same text.
const generated = readFileSync(
  new URL("../../../../themes/demo/generated/styles.css", import.meta.url),
  "utf8",
);

describe("generateCss", () => {
  it("writes the demo theme's stylesheet byte for byte as Go does", () => {
    expect(generateCss(parseStylesConfig(stylesFile))).toBe(generated);
  });

  it("leaves out every breakpoint rule in the editor's copy", () => {
    const css = generateCss(parseStylesConfig(stylesFile), false);
    expect(css).not.toContain("@media");
    expect(css).toContain(".rubrel-padding-top-space-4");
    expect(css).not.toContain(".rubrel-md-");
  });
});
