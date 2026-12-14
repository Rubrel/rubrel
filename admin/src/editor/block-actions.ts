import { Extension, type Editor } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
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
  // More chords for the same action, Gutenberg's where ours differ. "Access" is Gutenberg's access
  // modifier: ⌃⌥ on Apple, Shift+Alt elsewhere.
  aliases?: readonly string[];
  // A chord shown in menus and the help, but handled elsewhere: Mod-c and Mod-x copy whole blocks
  // through the clipboard events (block-clipboard.ts), and copy text otherwise.
  hint?: string;
  // Shown on the block toolbar only where it applies (actions on a range of blocks), instead of disabled.
  contextual?: boolean;
  // Acts on every block of a multi-selection (block-range.ts). Other actions are disabled there:
  // they would only change the first block while all of them are shown selected.
  range?: boolean;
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
    // Both platforms are checked: an alias may only collide once its access modifier is resolved.
    const keys = [...actionShortcuts(action, "MacIntel"), ...actionShortcuts(action, "")];
    for (const key of keys) {
      const owner = shortcuts.get(key);
      if (owner && owner !== action.id) {
        throw new Error(`block action "${action.id}": shortcut ${key} is taken by "${owner}"`);
      }
    }
    const enabled = action.enabled;
    actions.set(action.id, {
      ...action,
      enabled: (context) => (action.range || !context.block.count) && enabled(context),
    });
    keys.forEach((key) => shortcuts.set(key, action.id));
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
    icon: "arrow-up",
    group: "toolbar",
    shortcut: "Alt-Shift-ArrowUp",
    aliases: ["Mod-Shift-Alt-t"],
    range: true,
    enabled: ({ block }) => block.index > 0,
    run: ({ editor }) => editor.chain().focus().moveBlock("up").run(),
  },
  {
    id: "block.moveDown",
    label: "editor.toolbar.down",
    icon: "arrow-down",
    group: "toolbar",
    shortcut: "Alt-Shift-ArrowDown",
    aliases: ["Mod-Shift-Alt-y"],
    range: true,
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
    icon: "corner-left-up",
    group: "toolbar",
    enabled: (context) => parentPos(context) !== null,
    run: (context) => {
      const pos = parentPos(context);
      return pos !== null && context.editor.chain().focus().setNodeSelection(pos).run();
    },
  },
];

// Binds every action that has a shortcut. A shortcut does nothing (and lets the key through)
// when its action does not apply to the current block. Chords are matched exactly: ProseMirror's
// keymap would also run Mod-Alt-t for Mod-Shift-Alt-t (it retries a letter without Shift), which
// inserted a block where Gutenberg's habit is to move it.
export function blockActionsExtension(actions: BlockActions, registry: BlockRegistry) {
  return Extension.create({
    name: "blockActions",
    addProseMirrorPlugins() {
      const editor = this.editor;
      return [
        new Plugin({
          key: new PluginKey("blockActions"),
          props: {
            handleKeyDown: (_view, event) => {
              const action = actions
                .list()
                .find((candidate) =>
                  actionShortcuts(candidate).some((shortcut) => matchesShortcut(event, shortcut)),
                );
              return action !== undefined && runBlockAction(action, editor, registry);
            },
          },
        }),
      ];
    },
  });
}

const APPLE = /Mac|iPhone|iPad/;

// Every chord of an action on this platform, its own shortcut first, without repeats ("Access-z"
// is "Shift-Alt-z" outside Apple devices).
export function actionShortcuts(
  action: Pick<BlockAction, "shortcut" | "aliases">,
  platform = globalThis.navigator?.platform ?? "",
): string[] {
  const access = APPLE.test(platform) ? "Ctrl-Alt" : "Shift-Alt";
  const all = [action.shortcut, ...(action.aliases ?? [])].flatMap((shortcut) =>
    shortcut ? [shortcut.replace("Access", access)] : [],
  );
  return [...new Set(all)];
}
// Punctuation keys read from their place on the keyboard when Shift changes the character
// (Shift+, types "<" on a US layout).
const KEY_CODES: Record<string, string> = { ",": "Comma" };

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

function sameKey(event: Parameters<typeof matchesShortcut>[0], key: string, apple: boolean): boolean {
  // With Option, macOS types another character (Option-o gives "ø"): the key's letter in the
  // current layout (keyCode, as ProseMirror reads it) decides then, so Z stays Z on AZERTY and
  // QWERTZ. Only there: elsewhere Alt does not change the character, and AltGr's is a character.
  const letter = event.keyCode ? String.fromCharCode(event.keyCode) : event.code?.slice(3);
  return (
    event.key.toLowerCase() === key.toLowerCase() ||
    (apple && event.altKey && key.length === 1 && letter?.toLowerCase() === key.toLowerCase()) ||
    (KEY_CODES[key] !== undefined && event.code === KEY_CODES[key])
  );
}

// Whether a key event is the given shortcut, for shortcuts handled outside ProseMirror (panels).
export function matchesShortcut(
  event: Pick<KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey"> & {
    code?: string;
    keyCode?: number;
  },
  shortcut: string,
  platform = globalThis.navigator?.platform ?? "",
): boolean {
  const parts = shortcut.split("-");
  const key = parts.pop() ?? "";
  const apple = APPLE.test(platform);
  // Outside Apple devices AltGr is reported as Ctrl+Alt: a character it typed (AltGr+C gives "ć" in
  // Polish) is text, never a Ctrl+Alt chord. ProseMirror's keymap makes the same exception.
  const altGr =
    !apple &&
    event.ctrlKey &&
    event.altKey &&
    event.key.length === 1 &&
    event.key.toLowerCase() !== key.toLowerCase();
  if (altGr) return false;
  const wants = new Set(parts.map((part) => (part === "Mod" ? (apple ? "Meta" : "Ctrl") : part)));
  return (
    sameKey(event, key, apple) &&
    event.metaKey === wants.has("Meta") &&
    event.ctrlKey === wants.has("Ctrl") &&
    event.altKey === wants.has("Alt") &&
    event.shiftKey === wants.has("Shift")
  );
}
