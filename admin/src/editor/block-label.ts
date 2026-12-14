import { t, type MessageKey } from "../i18n";
import type { BlockRegistry } from "./registry";

const CORE_LABELS: Record<string, MessageKey> = {
  paragraph: "editor.block.paragraph",
  heading: "editor.block.heading",
  blockquote: "editor.block.blockquote",
  bulletList: "editor.block.bulletList",
  orderedList: "editor.block.orderedList",
  codeBlock: "editor.block.codeBlock",
  horizontalRule: "editor.block.horizontalRule",
};

// Name of a block type as shown to editors: the schema title for registered blocks. `styled` adds the
// list view's mark for a block with styles of its own (ADR 0042).
export function blockLabel(type: string, registry: BlockRegistry, styled = false): string {
  const key = CORE_LABELS[type];
  const label = registry.get(type)?.title ?? (key ? t(key) : type);
  return styled ? `${label} · ${t("editor.listView.styled")}` : label;
}

const CORE_ICONS: Record<string, string> = {
  paragraph: "pilcrow",
  heading: "heading",
  blockquote: "quote",
  bulletList: "list",
  orderedList: "list-ordered",
  listItem: "list",
  codeBlock: "code",
  horizontalRule: "minus",
};

// Icon of a block type (icon-set.ts): the schema's for registered blocks, ours for the core text
// blocks. A heading shows its level.
export function blockIcon(type: string, registry: BlockRegistry, level?: number | null): string {
  if (type === "heading" && level) return `heading-${level}`;
  return registry.get(type)?.["x-rubrel"].icon ?? CORE_ICONS[type] ?? "box";
}
