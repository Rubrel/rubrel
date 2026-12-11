import hero from "../../themes/demo/blocks/hero.schema.json";
import type { BlockRegistry } from "./editor";

// The demo theme contributes its blocks through the editor's public interface only (ADR 0037).
export function registerDemoTheme(registry: BlockRegistry): void {
  registry.register(hero);
}
