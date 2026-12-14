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
