import { defaultProps, parseBlockSchema, type BlockSchema } from "./schema";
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
]);

export type BlockRegistry = {
  register(raw: unknown): BlockSchema;
  get(name: string): BlockSchema | undefined;
  list(): readonly BlockSchema[];
};

export function createBlockRegistry(): BlockRegistry {
  const blocks = new Map<string, BlockSchema>();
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
  };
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
  }
}

// The smallest valid content for a new block: containers get their minimum children.
export function newBlock(registry: BlockRegistry, schema: BlockSchema): BlockDocument {
  const meta = schema["x-rubrel"];
  const node: BlockDocument = { type: meta.name, attrs: defaultProps(schema) };
  if (meta.content === "blocks") {
    node.content = [{ type: "paragraph" }];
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
