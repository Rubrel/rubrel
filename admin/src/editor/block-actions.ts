import { Extension, type Editor } from "@tiptap/core";
import { t, type MessageKey } from "../i18n";
import { blockLabel } from "./block-label";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";

// The block the action applies to: the selected node or the block around the cursor.
export type BlockTarget = NonNullable<ReturnType<typeof locateBlock>>;

export type BlockActionContext = { editor: Editor; registry: BlockRegistry; block: BlockTarget };

// Where an action shows: the block toolbar's own buttons, or a section of its "More options" menu.
export type BlockActionGroup = "toolbar" | "insert" | "transform" | "edit" | "remove";

// One block action, declared once: the block toolbar, its menu, the keyboard shortcut and the shortcuts
// help all read this list, and so will the ⌘K palette (ADR 0014). Nothing else defines actions.
export type BlockAction = {
  id: string;
  label: MessageKey;
  // A more precise name for the current block ("Select parent block: Column"); defaults to label.
  describe?: (context: BlockActionContext) => string;
  // Short glyph shown on the block toolbar and in menus (aria-hidden; the label is the accessible name).
  icon: string;
  group: BlockActionGroup;
  // Tiptap key notation ("Mod-Shift-d", "Alt-Shift-ArrowUp"); Mod is ⌘ on Apple, Ctrl elsewhere.
  shortcut?: string;
  // Shown on the block toolbar only where it applies (actions on a range of blocks), instead of disabled.
  contextual?: boolean;
  enabled: (context: BlockActionContext) => boolean;
  run: (context: BlockActionContext) => boolean;
};

export type BlockActions = {
  register(action: BlockAction): void;
  list(): readonly BlockAction[];
  get(id: string): BlockAction | undefined;
};

export function createBlockActions(initial: readonly BlockAction[] = []): BlockActions {
  const actions = new Map<string, BlockAction>();
  const shortcuts = new Map<string, string>();
  const registerOne = (action: BlockAction) => {
    if (actions.has(action.id)) throw new Error(`block action "${action.id}" is already registered`);
    const owner = action.shortcut ? shortcuts.get(action.shortcut) : undefined;
    if (action.shortcut && owner) {
      throw new Error(`block action "${action.id}": shortcut ${action.shortcut} is taken by "${owner}"`);
    }
    actions.set(action.id, action);
    if (action.shortcut) shortcuts.set(action.shortcut, action.id);
  };
  initial.forEach(registerOne);
  return { register: registerOne, list: () => [...actions.values()], get: (id) => actions.get(id) };
}

export function actionContext(editor: Editor, registry: BlockRegistry): BlockActionContext | null {
  const block = locateBlock(editor.state, registry);
  return block ? { editor, registry, block } : null;
}

// Runs an action on the current block, if it applies there.
export function runBlockAction(action: BlockAction, editor: Editor, registry: BlockRegistry): boolean {
  const context = actionContext(editor, registry);
  return context !== null && action.enabled(context) && action.run(context);
}

const parentPos = ({ editor, block }: BlockActionContext) =>
  block.parentDepth > 0 ? editor.state.doc.resolve(block.start).before(block.parentDepth) : null;

const siblings = ({ editor, block }: BlockActionContext) =>
  editor.state.doc.resolve(block.start).node(block.parentDepth).childCount;

// The core actions, shown as the block toolbar's buttons. Lots add theirs with register().
export const CORE_BLOCK_ACTIONS: readonly BlockAction[] = [
  {
    id: "block.moveUp",
    label: "editor.toolbar.up",
    icon: "↑",
    group: "toolbar",
    shortcut: "Alt-Shift-ArrowUp",
    enabled: ({ block }) => block.index > 0,
    run: ({ editor }) => editor.chain().focus().moveBlock("up").run(),
  },
  {
    id: "block.moveDown",
    label: "editor.toolbar.down",
    icon: "↓",
    group: "toolbar",
    shortcut: "Alt-Shift-ArrowDown",
    // A range of blocks (block-range.ts) moves as one: its last block must have a next sibling.
    enabled: (context) => context.block.index + (context.block.count ?? 1) < siblings(context),
    run: ({ editor }) => editor.chain().focus().moveBlock("down").run(),
  },
  {
    id: "block.selectParent",
    label: "editor.toolbar.selectParent",
    describe: (context) => {
      const pos = parentPos(context);
      const parent = pos === null ? null : context.editor.state.doc.nodeAt(pos);
      return parent
        ? t("editor.toolbar.parent", { block: blockLabel(parent.type.name, context.registry) })
        : t("editor.toolbar.selectParent");
    },
    icon: "⤒",
    group: "toolbar",
    enabled: (context) => parentPos(context) !== null,
    run: (context) => {
      const pos = parentPos(context);
      return pos !== null && context.editor.chain().focus().setNodeSelection(pos).run();
    },
  },
];

// Binds every action that has a shortcut. A shortcut does nothing (and lets the key through)
// when its action does not apply to the current block.
export function blockActionsExtension(actions: BlockActions, registry: BlockRegistry) {
  return Extension.create({
    name: "blockActions",
    addKeyboardShortcuts() {
      const editor = this.editor;
      return Object.fromEntries(
        actions
          .list()
          .filter((action) => action.shortcut)
          .map((action) => [action.shortcut, () => runBlockAction(action, editor, registry)]),
      );
    },
  });
}

const APPLE = /Mac|iPhone|iPad/;
const KEY_NAMES: Record<string, string> = { ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→" };

// "Mod-Shift-d" → "⌘⇧D" on Apple devices, "Ctrl+Shift+D" elsewhere: for menus and the help dialog.
export function formatShortcut(shortcut: string, platform = globalThis.navigator?.platform ?? ""): string {
  const apple = APPLE.test(platform);
  const parts = shortcut.split("-").map((part) => {
    switch (part) {
      case "Mod":
        return apple ? "⌘" : "Ctrl";
      case "Alt":
        return apple ? "⌥" : "Alt";
      case "Shift":
        return apple ? "⇧" : "Shift";
      case "Ctrl":
        return apple ? "⌃" : "Ctrl";
      default:
        return KEY_NAMES[part] ?? (part.length === 1 ? part.toUpperCase() : part);
    }
  });
  return parts.join(apple ? "" : "+");
}

export function actionLabel(action: BlockAction, context: BlockActionContext | null): string {
  return context && action.describe ? action.describe(context) : t(action.label);
}

// Label with its shortcut, for tooltips: "Move block up (⌥⇧↑)".
export function actionTitle(action: BlockAction, context: BlockActionContext | null): string {
  const label = actionLabel(action, context);
  return action.shortcut ? `${label} (${formatShortcut(action.shortcut)})` : label;
}

// aria-keyshortcuts value: "Mod-Shift-d" → "Meta+Shift+D" on Apple devices, "Control+Shift+D" elsewhere.
export function ariaShortcut(shortcut: string, platform = globalThis.navigator?.platform ?? ""): string {
  const mod = APPLE.test(platform) ? "Meta" : "Control";
  return shortcut
    .split("-")
    .map((part) =>
      part === "Mod" ? mod : part === "Ctrl" ? "Control" : part.length === 1 ? part.toUpperCase() : part,
    )
    .join("+");
}

// Whether a key event is the given shortcut, for shortcuts handled outside ProseMirror (panels).
export function matchesShortcut(
  event: Pick<KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey"> & { code?: string },
  shortcut: string,
  platform = globalThis.navigator?.platform ?? "",
): boolean {
  const parts = shortcut.split("-");
  const key = parts.pop() ?? "";
  const apple = APPLE.test(platform);
  const wants = new Set(parts.map((part) => (part === "Mod" ? (apple ? "Meta" : "Ctrl") : part)));
  // With Alt, macOS types another character (Alt-o gives "ø"): the physical key decides then.
  const sameKey =
    event.key.toLowerCase() === key.toLowerCase() ||
    (event.altKey && event.code === `Key${key.toUpperCase()}`);
  return (
    sameKey &&
    event.metaKey === wants.has("Meta") &&
    event.ctrlKey === wants.has("Ctrl") &&
    event.altKey === wants.has("Alt") &&
    event.shiftKey === wants.has("Shift")
  );
}
