import { Extension, type Editor, type Range } from "@tiptap/core";
import { PluginKey, TextSelection } from "@tiptap/pm/state";
import Suggestion from "@tiptap/suggestion";
import { t, type MessageKey } from "../i18n";
import { newBlock, type BlockRegistry } from "./registry";
import type { BlockCategory } from "./schema";
import { firstTextblock } from "./text-cursor";
import type { BlockDocument } from "./types";

// The one list of insertable blocks: the `/` menu, the inserter panel and the block appender read it.
export type SlashItem = {
  id: string;
  title: string;
  description?: string;
  category: BlockCategory;
  content: BlockDocument;
};

// Core blocks are text blocks, except the divider.
const coreCategory = (id: string): BlockCategory => (id === "horizontalRule" ? "layout" : "text");

const CORE_ITEMS: { id: string; key: MessageKey; content: BlockDocument }[] = [
  { id: "heading2", key: "editor.insert.heading2", content: { type: "heading", attrs: { level: 2 } } },
  { id: "heading3", key: "editor.insert.heading3", content: { type: "heading", attrs: { level: 3 } } },
  {
    id: "bulletList",
    key: "editor.insert.bulletList",
    content: { type: "bulletList", content: [{ type: "listItem", content: [{ type: "paragraph" }] }] },
  },
  {
    id: "orderedList",
    key: "editor.insert.orderedList",
    content: { type: "orderedList", content: [{ type: "listItem", content: [{ type: "paragraph" }] }] },
  },
  {
    id: "blockquote",
    key: "editor.insert.blockquote",
    content: { type: "blockquote", content: [{ type: "paragraph" }] },
  },
  { id: "codeBlock", key: "editor.insert.codeBlock", content: { type: "codeBlock" } },
  { id: "horizontalRule", key: "editor.insert.horizontalRule", content: { type: "horizontalRule" } },
];

export function slashItems(registry: BlockRegistry): SlashItem[] {
  const core = CORE_ITEMS.map(({ id, key, content }) => ({
    id,
    title: t(key),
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
      category: schema["x-rubrel"].category,
      content: newBlock(registry, schema),
    }));
  return [...core, ...blocks];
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
