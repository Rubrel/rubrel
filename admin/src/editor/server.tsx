import type { JSONContent } from "@tiptap/core";
import { MarkdownManager } from "@tiptap/markdown";
import { renderToReactElement } from "@tiptap/static-renderer/pm/react";
import type { ReactNode } from "react";
import { isSilent, withoutSilentBlocks } from "./block-markdown";
import { BlockScope } from "../theme/block-scope";
import { Button, Callout, Details, Spacer, Table } from "./core-components";
import { coreExtensions } from "./extensions";
import type { BlockRegistry } from "./registry";
import type { BlockDocument } from "./types";

// Rendering without an editor: server-side React for themes (ADR 0007) and Markdown for agents
// (ADR 0022). Kept out of index.ts so the admin entry never pulls these in.

// Core blocks whose server HTML needs real elements; a theme's components take precedence.
const coreNodeMapping = { table: Table, details: Details, callout: Callout, button: Button, spacer: Spacer };

export type BlockComponent = (props: { attrs: Record<string, unknown>; children?: ReactNode }) => ReactNode;

// Renders a document to React. A theme maps block names to its own components; any block it does
// not map renders with the editor's default HTML structure.
export function renderDocument(
  document: BlockDocument,
  registry: BlockRegistry,
  components: Record<string, BlockComponent> = {},
): ReactNode {
  const nodeMapping = Object.fromEntries(
    Object.entries(components).map(([name, Component]) => [
      name,
      ({ node, children }: { node: { attrs: Record<string, unknown> }; children?: ReactNode }) => (
        <BlockScope attrs={node.attrs} schema={registry.get(name)}>
          <Component attrs={node.attrs}>{children}</Component>
        </BlockScope>
      ),
    ]),
  );
  return renderToReactElement({
    content: document as JSONContent,
    extensions: coreExtensions(registry),
    options: { nodeMapping: { ...coreNodeMapping, ...nodeMapping } },
  });
}

export function toMarkdown(document: BlockDocument, registry: BlockRegistry): string {
  return new MarkdownManager({ extensions: coreExtensions(registry) })
    .serialize(withoutSilentBlocks(document, (type) => isSilent(registry.get(type))) as JSONContent)
    .trim();
}
