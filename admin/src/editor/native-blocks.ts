import blockquote from "../../../core/blocks/schemas/native/blockquote.schema.json";
import bulletList from "../../../core/blocks/schemas/native/bulletList.schema.json";
import heading from "../../../core/blocks/schemas/native/heading.schema.json";
import orderedList from "../../../core/blocks/schemas/native/orderedList.schema.json";
import paragraph from "../../../core/blocks/schemas/native/paragraph.schema.json";
import type { BlockRegistry } from "./registry";

// The editor's own text nodes, lists and quotes take block styles too (ADR 0042). They have no block schema: only
// what they support is declared, in files Go reads as well (core/blocks/schemas/native).
export const NATIVE_STYLED: Record<string, { "x-rubrel": { name: string; supports: unknown } }> = {
  paragraph,
  heading,
  bulletList,
  orderedList,
  blockquote,
};

// What says which styles a block type takes: its schema, or a text node's declaration.
export const styleSchema = (registry: BlockRegistry, type: string) =>
  registry.get(type) ?? NATIVE_STYLED[type];
