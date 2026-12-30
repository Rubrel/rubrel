import { localizeSchema } from "../i18n";
import { CORE_BLOCKS } from "./core-blocks";
import { parsePattern, type Pattern } from "./patterns";
import { defaultProps, parseBlockSchema, type BlockSchema } from "./schema";
import { emptyRows } from "./table-content";
import type { BlockDocument } from "./types";

// Node types owned by the editor core: a registered block may not reuse these names.
const RESERVED = new Set([
  "doc",
  "text",
  "paragraph",
  "heading",
  "blockquote",
  "bulletList",
  "orderedList",
  "listItem",
  "codeBlock",
  "horizontalRule",
  "hardBreak",
  "tableRow",
  "tableCell",
]);

export type BlockRegistry = {
  register(raw: unknown): BlockSchema;
  get(name: string): BlockSchema | undefined;
  list(): readonly BlockSchema[];
  // Patterns supplied by themes, checked against the blocks registered before them (patterns.ts).
  registerPattern(raw: unknown): Pattern;
  patterns(): readonly Pattern[];
};

// An empty registry, for tests and tools; editors use createBlockRegistry.
export function createEmptyBlockRegistry(): BlockRegistry {
  const blocks = new Map<string, BlockSchema>();
  const patterns = new Map<string, Pattern>();
  return {
    register(raw) {
      const schema = parseBlockSchema(raw);
      const name = schema["x-rubrel"].name;
      if (RESERVED.has(name) || blocks.has(name)) {
        throw new Error(`block schema ${schema.$id}: block name "${name}" is already taken`);
      }
      blocks.set(name, schema);
      return schema;
    },
    get: (name) => blocks.get(name),
    list: () => [...blocks.values()],
    registerPattern(raw) {
      const pattern = parsePattern(raw, (type) => blocks.get(type), RESERVED);
      if (patterns.has(pattern.name)) throw new Error(`pattern ${pattern.name}: name is already taken`);
      patterns.set(pattern.name, pattern);
      return pattern;
    },
    patterns: () => [...patterns.values()],
  };
}

// A registry with the core layout blocks; themes and modules register theirs on top.
export function createBlockRegistry(): BlockRegistry {
  const registry = createEmptyBlockRegistry();
  CORE_BLOCKS.forEach((schema) => registry.register(localizeSchema(schema)));
  return registry;
}

// Checks that every block a container refers to exists, once all blocks are registered.
export function assertResolvable(registry: BlockRegistry): void {
  for (const schema of registry.list()) {
    const meta = schema["x-rubrel"];
    const refs = [
      ...(typeof meta.content === "object" ? meta.content.only : []),
      ...(meta.parent ? [meta.parent] : []),
    ];
    for (const ref of refs) {
      if (!registry.get(ref)) {
        throw new Error(`block schema ${schema.$id}: refers to unknown block "${ref}"`);
      }
    }
    checkLayoutProps(registry, schema);
  }
}

// A layout may only set props the child block declares, with values its schema allows.
function checkLayoutProps(registry: BlockRegistry, schema: BlockSchema): void {
  const meta = schema["x-rubrel"];
  const child = typeof meta.content === "object" ? registry.get(meta.content.only[0] ?? "") : undefined;
  for (const layout of meta.layouts ?? []) {
    for (const props of layout.children) {
      for (const [key, value] of Object.entries(props)) {
        const property = child?.properties?.[key];
        if (!property || (property.enum && !property.enum.includes(value as string | number))) {
          throw new Error(`block schema ${schema.$id}: layout "${layout.title}" sets an invalid "${key}"`);
        }
      }
    }
  }
}

// The smallest valid content for a new block: containers get their minimum children.
export function newBlock(registry: BlockRegistry, schema: BlockSchema): BlockDocument {
  const meta = schema["x-rubrel"];
  const node: BlockDocument = { type: meta.name, attrs: defaultProps(schema) };
  if (meta.content === "blocks") {
    node.content = [{ type: "paragraph" }];
  } else if (meta.content === "table") {
    node.content = emptyRows();
  } else if (typeof meta.content === "object") {
    const child = registry.get(meta.content.only[0] ?? "");
    if (child) {
      node.content = Array.from({ length: Math.max(1, meta.content.min ?? 1) }, () =>
        newBlock(registry, child),
      );
    }
  }
  return node;
}
