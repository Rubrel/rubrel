import { createContext, type ComponentType } from "react";
import { CORE_BLOCKS } from "../editor/core-blocks";
import type { BlockSchema } from "../editor/schema";
import type { BlockProps } from "./types";

export type Node = {
  type: string;
  attrs?: Record<string, unknown>;
  // Written by Go's view builder (core/render): the block's resolved style classes and HTML id
  // (ADR 0042). Engines print them as they are and never compute them.
  classes?: string[];
  id?: string;
  content?: Node[];
  marks?: { type: string; attrs?: Record<string, unknown> }[];
  text?: string;
};

export type Kit = {
  schemas: Map<string, BlockSchema>;
  components: Record<string, ComponentType<BlockProps>>;
  // Called before a theme block renders, so a failure can be traced to its block.
  enter?: (id: string, type: string) => void;
};

export function createKit(themeBlocks: unknown[], components: Kit["components"]): Kit {
  const schemas = new Map<string, BlockSchema>();
  for (const raw of [...CORE_BLOCKS, ...themeBlocks]) {
    const schema = raw as BlockSchema;
    schemas.set(schema["x-rubrel"].name, schema);
  }
  return { schemas, components };
}

export const KitContext = createContext<Kit | null>(null);

// Every block document among an entry's fields, in stored order: the rule Go's Markdown follows.
export function documents(fields: Record<string, unknown> | undefined): Node[] {
  return Object.values(fields ?? {}).filter(
    (value): value is Node => typeof value === "object" && value !== null && (value as Node).type === "doc",
  );
}
