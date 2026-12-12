import type { ThemeCanvas } from "../editor";
import css from "../../../themes/demo/theme.css?inline";
import { demoComponents } from "./components";

// What the demo theme gives the editor to show its blocks in the canvas (ADR 0041).
export const demoCanvas: ThemeCanvas = { components: demoComponents, css };

// A theme whose hero throws: the end-to-end tests load it with `?theme=broken` to check that the canvas
// falls back to the block's summary.
export const brokenCanvas: ThemeCanvas = {
  components: {
    hero: () => {
      throw new Error("the hero is broken on purpose");
    },
  },
  css,
};
