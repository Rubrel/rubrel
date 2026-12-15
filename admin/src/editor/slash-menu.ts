import { Extension, type Editor, type Range } from "@tiptap/core";
import { PluginKey, TextSelection } from "@tiptap/pm/state";
import Suggestion from "@tiptap/suggestion";
import { t, type MessageKey } from "../i18n";
import { blockIcon } from "./block-label";
import { preferences } from "./preferences";
import { newBlock, type BlockRegistry } from "./registry";
import type { BlockCategory } from "./schema";
import { firstTextblock } from "./text-cursor";
import type { BlockDocument } from "./types";

// The one list of insertable blocks: the `/` menu, the inserter panel and the block appender read it.
export type SlashItem = {
  id: string;
  title: string;
  description?: string;
  icon: string;
  category: BlockCategory;
  content: BlockDocument;
};

// Order of the block categories, and their names, in every insertion list.
export const CATEGORIES: readonly BlockCategory[] = ["text", "layout", "media", "theme"];

export const CATEGORY_LABELS: Record<BlockCategory, MessageKey> = {
  text: "editor.category.text",
  layout: "editor.category.layout",
  media: "editor.category.media",
  theme: "editor.category.theme",
};

// Core blocks are text blocks, except the divider.
const coreCategory = (id: string): BlockCategory => (id === "horizontalRule" ? "layout" : "text");

type CoreItem = { id: string; key: MessageKey; hint: MessageKey; icon: string; content: BlockDocument };

const list = (type: string): BlockDocument => ({
  type,
  content: [{ type: "listItem", content: [{ type: "paragraph" }] }],
});

const core = (id: string, hint: string, icon: string, content: BlockDocument): CoreItem => ({
  id,
  key: `editor.insert.${id}` as MessageKey,
  hint: `editor.describe.${hint}` as MessageKey,
  icon,
  content,
});

const CORE_ITEMS: CoreItem[] = [
  core("heading2", "heading2", "heading-2", { type: "heading", attrs: { level: 2 } }),
  core("heading3", "heading3", "heading-3", { type: "heading", attrs: { level: 3 } }),
  core("bulletList", "bulletList", "list", list("bulletList")),
  core("orderedList", "orderedList", "list-ordered", list("orderedList")),
  core("blockquote", "blockquote", "quote", { type: "blockquote", content: [{ type: "paragraph" }] }),
  core("codeBlock", "codeBlock", "code", { type: "codeBlock" }),
  core("horizontalRule", "horizontalRule", "minus", { type: "horizontalRule" }),
];

// The blocks of every category together, in the categories' order, so that the arrow keys follow
// what the lists show.
// `all` keeps the blocks editors hid in their preferences, for the dialog that hides them.
export function slashItems(registry: BlockRegistry, all = false): SlashItem[] {
  const text = CORE_ITEMS.map(({ id, key, hint, icon, content }) => ({
    id,
    title: t(key),
    description: t(hint),
    icon,
    category: coreCategory(id),
    content,
  }));
  const blocks = registry
    .list()
    .filter((schema) => !schema["x-rubrel"].hidden && !schema["x-rubrel"].parent)
    .map((schema) => ({
      id: schema["x-rubrel"].name,
      title: schema.title,
      description: schema.description,
      icon: blockIcon(schema["x-rubrel"].name, registry),
      category: schema["x-rubrel"].category,
      content: newBlock(registry, schema),
    }));
  const hidden = all ? [] : preferences().hidden;
  return [...text, ...blocks]
    .filter((item) => !hidden.includes(item.id))
    .sort((a, b) => CATEGORIES.indexOf(a.category) - CATEGORIES.indexOf(b.category));
}

export const optionId = (id: string) => `rubrel-slash-${id}`;

export function filterItems(items: SlashItem[], query: string): SlashItem[] {
  const needle = query.trim().toLowerCase();
  return needle === "" ? items : items.filter((item) => item.title.toLowerCase().includes(needle));
}

export type MenuState = {
  items: SlashItem[];
  active: number;
  // Where the "/" is now: read again as the page scrolls.
  rect: (() => DOMRect | null) | null;
  choose: (item: SlashItem) => void;
};

// A tiny external store: the suggestion plugin writes, the React menu reads (useSyncExternalStore).
export function createMenuStore() {
  let state: MenuState | null = null;
  const listeners = new Set<() => void>();
  const set = (next: MenuState | null) => {
    state = next;
    listeners.forEach((listener) => listener());
  };
  return {
    get: () => state,
    set,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    move(delta: number) {
      if (state && state.items.length > 0) {
        set({ ...state, active: (state.active + delta + state.items.length) % state.items.length });
      }
    },
  };
}

export type MenuStore = ReturnType<typeof createMenuStore>;

function handleKey(store: MenuStore, event: KeyboardEvent): boolean {
  const state = store.get();
  if (!state) return false;
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    store.move(event.key === "ArrowDown" ? 1 : -1);
    return true;
  }
  if (event.key === "Enter") {
    const item = state.items[state.active];
    if (item) state.choose(item);
    return item !== undefined;
  }
  if (event.key === "Escape") {
    store.set(null);
    return true;
  }
  return false;
}

// Inserts the block and, for containers, puts the cursor in its first text block (the first
// column of new columns), as the editor would after creating an empty paragraph.
function insert(editor: Editor, range: Range, item: SlashItem): void {
  const isContainer = item.content.content !== undefined;
  editor
    .chain()
    .focus()
    .deleteRange(range)
    .insertContent(structuredClone(item.content))
    .command(({ tr }) => {
      if (!isContainer) return true;
      const target = firstTextblock(tr.doc, range.from);
      if (target !== null) tr.setSelection(TextSelection.create(tr.doc, target));
      return true;
    })
    .run();
}

export function slashMenu(registry: BlockRegistry, store: MenuStore) {
  const items = slashItems(registry);
  return Extension.create({
    name: "slashMenu",
    addProseMirrorPlugins() {
      return [
        Suggestion<SlashItem, SlashItem>({
          editor: this.editor,
          pluginKey: new PluginKey("slashMenu"),
          char: "/",
          // Blocks are inserted between blocks, never inside a table cell or a button label. As in
          // Gutenberg, "/" opens the menu at the start of a block only: "and/or" mid-sentence does not.
          allow: ({ state, range }) => {
            const $from = state.doc.resolve(range.from);
            return $from.parent.type.isInGroup("block") && range.from === $from.start();
          },
          items: ({ query }) => filterItems(items, query),
          command: ({ editor, range, props }) => insert(editor, range, props),
          render: () => ({
            onStart: (props) =>
              store.set({
                items: props.items,
                active: 0,
                rect: props.clientRect ?? null,
                choose: props.command,
              }),
            onUpdate: (props) =>
              store.set({
                items: props.items,
                active: 0,
                rect: props.clientRect ?? null,
                choose: props.command,
              }),
            onExit: () => store.set(null),
            onKeyDown: ({ event }) => handleKey(store, event),
          }),
        }),
      ];
    },
  });
}
