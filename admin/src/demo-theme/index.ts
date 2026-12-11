import hero from "../../../themes/demo/blocks/hero.schema.json";
import type { BlockRegistry } from "../editor";
import { Hero } from "./Hero";

// The demo theme contributes its blocks through the editor's public interface only (ADR 0037).
export function registerDemoTheme(registry: BlockRegistry): void {
  registry.register(hero);
}

// Components the theme renders its blocks with, server-side and in previews.
export const demoComponents = { hero: Hero };
