import hero from "../../../themes/demo/blocks/hero.schema.json";
import type { BlockRegistry } from "../editor";
import { Hero } from "./Hero";

// Every pattern file of the theme: adding a pattern is adding a JSON file.
const patterns = import.meta.glob<unknown>("../../../themes/demo/patterns/*.json", {
  eager: true,
  import: "default",
});

// The demo theme contributes its blocks through the editor's public interface only (ADR 0037).
// Patterns come after the blocks they use.
export function registerDemoTheme(registry: BlockRegistry): void {
  registry.register(hero);
  Object.values(patterns).forEach((pattern) => registry.registerPattern(pattern));
}

// Components the theme renders its blocks with, server-side and in previews.
export const demoComponents = { hero: Hero };
