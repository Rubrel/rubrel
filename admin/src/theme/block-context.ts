import { createContext, useContext, type ComponentType, type ReactNode } from "react";
import type { BlockSchema } from "../editor/schema";

// The theme kit (docs/specs/Rendering.md, ADR 0040): what a theme block's component shares with
// Rubrel's renderers and with the editor. It holds types and two contexts, and no editor code, so the
// public site and the Node renderer load only this. Themes import from "../theme", never from the editor.

// What a block's component receives: its props, defaults filled in, and its children for a container.
// Go resolves the block's style classes and HTML id (ADR 0042) for the server: the component prints them
// on its root element, next to its own classes, and computes nothing.
export type BlockProps = {
  attrs: Record<string, unknown>;
  children?: ReactNode;
  className?: string;
  id?: string;
};

// The block being rendered, set by whoever renders it (the server renderer, the editor's node view).
export type BlockContextValue = {
  attrs: Record<string, unknown>;
  schema?: BlockSchema;
  render: (block: BlockContextValue, prop: string, as?: string, className?: string) => ReactNode;
};

export const BlockContext = createContext<BlockContextValue | null>(null);

// What the editor adds around a block it edits in place (ADR 0040). Its Region replaces the static
// element of every inline prop; `inline` says which props those are (the others stay static).
export type RegionProps = {
  prop: string;
  as: string;
  className?: string;
};

export type Editing = {
  inline: (prop: string) => boolean;
  Region: ComponentType<RegionProps>;
};

export const EditingContext = createContext<Editing | null>(null);

export function useBlock(): BlockContextValue {
  const block = useContext(BlockContext);
  if (!block) throw new Error("A theme block component must be rendered by Rubrel (no block context)");
  return block;
}

// True while the block is edited in the canvas: a component may show what an editor needs (an empty
// button whose label is about to be typed) and hide it from visitors.
export function useEditing(): boolean {
  return useContext(EditingContext) !== null;
}
