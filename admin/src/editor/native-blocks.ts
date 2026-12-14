import heading from "../../../core/blocks/schemas/native/heading.schema.json";
import paragraph from "../../../core/blocks/schemas/native/paragraph.schema.json";
import type { BlockRegistry } from "./registry";

// The editor's own text nodes take block styles too (ADR 0042). They have no block schema: only
// what they support is declared, in files Go reads as well (core/blocks/schemas/native).
export const NATIVE_STYLED: Record<string, { "x-rubrel": { name: string; supports: unknown } }> = {
  paragraph,
  heading,
};

// What says which styles a block type takes: its schema, or a text node's declaration.
export const styleSchema = (registry: BlockRegistry, type: string) =>
  registry.get(type) ?? NATIVE_STYLED[type];
