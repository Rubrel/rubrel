import type { ComponentType } from "react";
import type { View } from "../../../sdk/typescript/src/view";
import type { BlockSchema } from "../editor/schema";
import type { BlockProps } from "./block-context";

// The theme kit (rendering plan, section 3), server side: what a theme gives Rubrel's renderer, and
// what the renderer gives the theme. The view is core/render.View in Go (ADR 0038).
// Its type is generated from it with the TypeScript SDK (ADR 0104), so the two cannot differ.

export type { LanguageLink, ListItem, MenuItem, View } from "../../../sdk/typescript/src/view";

export type Head = { title: string; meta?: { name: string; content: string }[] };

// A template renders a whole page body; head gives its title and meta, which Go escapes.
export type Template = { Body: ComponentType<{ view: View }>; head?: (view: View) => Head };

export type ThemeServer = {
  name: string;
  version: string;
  // The theme's block schemas; the core blocks are added by the kit.
  blocks: unknown[];
  components: Record<string, ComponentType<BlockProps>>;
  templates: Record<string, Template>;
};

export type { BlockProps, BlockSchema };
