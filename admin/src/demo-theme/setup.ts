import type { BlockRegistry } from "../editor";
import { registerDemoTheme } from "./index";

// What an editor needs of the demo theme, for the demo page and for the admin of a site that runs it:
// its blocks and patterns, then, on demand, its style file and the components and stylesheets that draw
// them in the canvas, the very files the public site serves (ADR 0041, ADR 0047).
export function demoEditorTheme(registry: BlockRegistry) {
  registerDemoTheme(registry);
  return {
    // The style file loads in a chunk of its own, once the editor is idle.
    loadStyles: () => import("../../../themes/demo/styles.json").then((module) => module.default),
    loadTheme: () => import("./canvas").then((module) => module.demoCanvas()),
  };
}
