import { Extension, type Editor } from "@tiptap/core";
import { Plugin, PluginKey, TextSelection, type EditorState } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import type { MessageKey } from "../i18n";
import type { BlockRegistry } from "./registry";
import { ALIGNABLE_BLOCKS, type TextAlignment } from "./text-align";

// Marks of the formatting toolbar, in Gutenberg's order. Shortcuts are the ones the StarterKit
// marks bind (strike and code differ from Gutenberg's Access-key ones).
export const FORMAT_MARKS: readonly { name: string; label: MessageKey; shortcut: string }[] = [
  { name: "bold", label: "editor.format.bold", shortcut: "Mod-b" },
  { name: "italic", label: "editor.format.italic", shortcut: "Mod-i" },
  { name: "strike", label: "editor.format.strike", shortcut: "Mod-Shift-s" },
  { name: "code", label: "editor.format.code", shortcut: "Mod-e" },
];

export const LINK_SHORTCUT = "Mod-k";

// What the toolbar shows for the current selection, or null when there is nothing to format: a
// collapsed caret (typing), a selected block, or text in a code block. Cheap on purpose: it runs
// on every transaction, keystrokes included, and is null and stable while typing.
export type FormatState = {
  from: number;
  to: number;
  marks: string[];
  link: boolean;
  // Null when the selection is not in a paragraph or a heading.
  align: TextAlignment | "default" | null;
};

export function formatState(editor: Editor): FormatState | null {
  const { selection } = editor.state;
  if (selection.empty || !(selection instanceof TextSelection) || selection.$from.parent.type.spec.code) {
    return null;
  }
  const block = selection.$from.parent;
  return {
    from: selection.from,
    to: selection.to,
    marks: FORMAT_MARKS.filter((mark) => editor.isActive(mark.name)).map((mark) => mark.name),
    link: editor.isActive("link"),
    align: ALIGNABLE_BLOCKS.includes(block.type.name) ? (block.attrs.textAlign ?? "default") : null,
  };
}

// What the block toolbar's text controls show: like formatState, but also for a caret (the marks
// that the next typed text gets). Null outside text, in code, or when a block is selected.
export function textFormatState(editor: Editor): FormatState | null {
  const { selection } = editor.state;
  if (!(selection instanceof TextSelection) || selection.$from.parent.type.spec.code) return null;
  if (!selection.$from.parent.isTextblock) return null;
  const block = selection.$from.parent;
  return {
    from: selection.from,
    to: selection.to,
    marks: FORMAT_MARKS.filter((mark) => editor.isActive(mark.name)).map((mark) => mark.name),
    link: editor.isActive("link"),
    align: ALIGNABLE_BLOCKS.includes(block.type.name) ? (block.attrs.textAlign ?? "default") : null,
  };
}

// Returns focus to the text, selection kept, then chains commands on it. Unlike Tiptap's focus
// command, which waits for the next frame, focus moves at once: the next key typed lands in the text.
export function inText(editor: Editor) {
  editor.view.focus();
  return editor.chain();
}

// Toggles an alignment on the paragraphs and headings of the selection; the active one goes back
// to the default, as in Gutenberg.
export function toggleAlignment(editor: Editor, align: TextAlignment, current: FormatState["align"]) {
  const textAlign = current === align ? null : align;
  const chain = inText(editor);
  ALIGNABLE_BLOCKS.forEach((type) => chain.updateAttributes(type, { textAlign }));
  return chain.run();
}

// Keys of the horizontal formatting toolbar (WAI-ARIA toolbar pattern): arrows, Home and End move
// between its buttons; Escape returns to the text with the selection kept.
type ToolbarKey = { key: string; currentTarget: Element; preventDefault(): void };

export function onToolbarKey(editor: Editor, event: ToolbarKey) {
  if (event.key === "Escape") {
    event.preventDefault();
    editor.view.focus();
    return;
  }
  const step = { ArrowLeft: -1, ArrowRight: 1, Home: -Infinity, End: Infinity }[event.key];
  if (step === undefined) return;
  const buttons = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>("button:enabled"));
  const at = buttons.findIndex((button) => button === document.activeElement);
  const next = Math.max(0, Math.min(buttons.length - 1, at + step));
  event.preventDefault();
  buttons[next]?.focus();
}

// Whether the link popover is open, kept in the editor state so the shortcut (here) and the
// popover (React) share it without a store of their own.
const linkEditing = new PluginKey<boolean>("linkEditing");

// The address of the link a caret is inside: the character after the caret is linked. At the link's
// end the caret is where typing goes on after the link, so there is none (the link mark is
// inclusive there, so isActive alone would depend on which transaction came last).
export function linkAtCaret(state: EditorState): string | null {
  const { selection } = state;
  const link = state.schema.marks.link;
  const after = selection.empty ? selection.$from.nodeAfter : null;
  const mark = link && after ? link.isInSet(after.marks) : undefined;
  return mark ? String(mark.attrs.href ?? "") : null;
}

export const isEditingLink = (state: EditorState) => linkEditing.getState(state) ?? false;

export function setLinkEditing(editor: Editor, open: boolean) {
  if (isEditingLink(editor.state) !== open) {
    editor.view.dispatch(editor.state.tr.setMeta(linkEditing, open).setMeta("addToHistory", false));
  }
}

// A text block that is a link itself (a button): its schema has a URI prop, which the link popover
// edits instead of a link mark (its label takes no marks).
export function blockLink(state: EditorState, registry: BlockRegistry) {
  const { $from } = state.selection;
  const props = $from.depth > 0 ? (registry.get($from.parent.type.name)?.properties ?? {}) : {};
  const key = Object.keys(props).find((name) => props[name]?.format === "uri");
  return key ? { pos: $from.before(), key, href: String($from.parent.attrs[key] ?? "") } : null;
}

export const setBlockLink = (
  chain: ReturnType<typeof inText>,
  target: NonNullable<ReturnType<typeof blockLink>>,
  href: string,
) => chain.command(({ tr }) => !!tr.setNodeAttribute(target.pos, target.key, href));

// Removes the link of the selection, or the address of a block that is a link (a button), and
// says whether there was one: Mod-Shift-k with no link lets the key through.
export function removeLink(editor: Editor, registry: BlockRegistry): boolean {
  const target = blockLink(editor.state, registry);
  if (target ? target.href === "" : !editor.isActive("link")) return false;
  const chain = inText(editor);
  if (target) setBlockLink(chain, target, "");
  else chain.extendMarkRange("link").unsetLink();
  return chain.run();
}

// Mod-k opens the link popover wherever a link can go, with or without selected text (Gutenberg).
export const Formatting = Extension.create<{ registry: BlockRegistry | null }>({
  name: "formatting",
  addOptions: () => ({ registry: null }),
  addProseMirrorPlugins() {
    return [
      new Plugin<boolean>({
        key: linkEditing,
        state: {
          init: () => false,
          apply: (tr, open) => (tr.getMeta(linkEditing) as boolean | undefined) ?? open,
        },
        // The text being linked stays marked while focus is in the link field, which hides the
        // browser's own selection.
        props: {
          decorations: (state) => {
            const { from, to, empty } = state.selection;
            return isEditingLink(state) && !empty
              ? DecorationSet.create(state.doc, [
                  Decoration.inline(from, to, { class: "rubrel-link-target" }),
                ])
              : null;
          },
        },
      }),
    ];
  },
  addKeyboardShortcuts() {
    return {
      [LINK_SHORTCUT]: () => {
        const { registry } = this.options;
        const linkable = registry !== null && blockLink(this.editor.state, registry) !== null;
        if (!linkable && !this.editor.can().setMark("link")) return false;
        setLinkEditing(this.editor, true);
        return true;
      },
    };
  },
});
