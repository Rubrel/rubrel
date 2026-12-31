import type { ThemeCanvas } from "../editor";
import { demoComponents } from "./components";

// A theme whose hero throws: the end-to-end tests load it with `?theme=broken` to check that the canvas
// falls back to the block's summary.
const brokenComponents = {
  hero: () => {
    throw new Error("the hero is broken on purpose");
  },
};

// What the demo theme gives the editor to show its blocks in the canvas (ADR 0041).
export async function demoCanvas(): Promise<ThemeCanvas> {
  // In the order of theme.json's "stylesheets", which is the order the site links them.
  const [content, blocks, theme] = await Promise.all([
    import("./content-stylesheet"),
    import("./blocks-stylesheet"),
    import("./stylesheet"),
  ]);
  const broken = new URLSearchParams(window.location.search).get("theme") === "broken";
  return {
    components: broken ? brokenComponents : demoComponents,
    css: content.default + blocks.default + theme.default,
  };
}
