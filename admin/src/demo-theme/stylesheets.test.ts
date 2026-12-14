import { readFileSync } from "node:fs";
import { describe, expect, it, vi } from "vitest";
import manifest from "../../../themes/demo/theme.json";
import { demoCanvas } from "./canvas";

// Spec: ADR 0047. The editor styles the canvas from the files theme.json declares, which are the ones
// the site serves (core/render's assets test reads the same manifest).
const source = (name: string) =>
  readFileSync(new URL(`../../../themes/demo/${name}`, import.meta.url), "utf8");

// The build rewrites the font paths, and drops comments and blank lines: nothing else.
const comparable = (css: string) =>
  css
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/url\([^)]*?([^/"'(]+\.woff2)[^)]*\)/g, "url($1)")
    .replace(/["']/g, "")
    .replace(/\s+/g, "");

describe("the demo theme's stylesheets in the editor", () => {
  it("are the manifest's, in its order, and nothing else", async () => {
    vi.stubGlobal("window", { location: { search: "" } });
    const { css } = await demoCanvas();
    expect(comparable(css ?? "")).toBe(comparable(manifest.stylesheets.map(source).join("")));
  });
});
