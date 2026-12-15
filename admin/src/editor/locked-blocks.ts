import { Extension } from "@tiptap/core";
import { Mark, type Node as PMNode } from "@tiptap/pm/model";
import { Plugin } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { t } from "../i18n";
import type { BlockAction } from "./block-actions";
import { announce } from "./block-clipboard";

// Spec: F-EDIT-02, ADR 0080. A template may lock a block (attrs.locked), and what is inside it with it. A
// person who does not manage templates cannot change, move, remove, add or unlock a locked block: the
// editor refuses the change and says so, and the server refuses it as well (core/content/blocklocks.go).
// Someone who manages templates sees the blocks marked and may lock and unlock them.

// The locked blocks of a document, outermost first; what is inside one is part of it.
function lockedIn(doc: PMNode): PMNode[] {
  const found: PMNode[] = [];
  doc.descendants((node) => {
    if (node.attrs.locked !== true) return true;
    found.push(node);
    return false;
  });
  return found;
}

// The same block, whatever ids the editor gave it meanwhile: the server compares them the same way.
function same(a: PMNode, b: PMNode): boolean {
  if (
    a.type !== b.type ||
    a.text !== b.text ||
    a.childCount !== b.childCount ||
    !Mark.sameSet(a.marks, b.marks)
  ) {
    return false;
  }
  for (const key of new Set([...Object.keys(a.attrs), ...Object.keys(b.attrs)])) {
    if (key !== "id" && JSON.stringify(a.attrs[key]) !== JSON.stringify(b.attrs[key])) return false;
  }
  for (let index = 0; index < a.childCount; index++) {
    if (!same(a.child(index), b.child(index))) return false;
  }
  return true;
}

const changed = (before: PMNode, after: PMNode) => {
  const a = lockedIn(before);
  const b = lockedIn(after);
  return a.length !== b.length || a.some((node, index) => !same(node, b[index] as PMNode));
};

// `types` are the blocks that may be locked; `canLock` is whether the actor holds templates.manage.
export const lockedBlocks = (types: string[], canLock: boolean) =>
  Extension.create({
    name: "lockedBlocks",
    addStorage: () => ({ canLock }),
    addGlobalAttributes: () => [
      {
        types,
        attributes: {
          locked: {
            default: false,
            keepOnSplit: false,
            parseHTML: (element) => element.hasAttribute("data-locked"),
            renderHTML: (attrs) => (attrs.locked ? { "data-locked": "true" } : {}),
          },
        },
      },
    ],
    addProseMirrorPlugins() {
      const { editor } = this;
      return [
        new Plugin({
          filterTransaction: (tr, state) => {
            if (canLock || !tr.docChanged || !changed(state.doc, tr.doc)) return true;
            // Tidying that the editor does itself, such as an id, is refused quietly.
            if (!tr.getMeta("appendedTransaction")) announce(editor, t("editor.status.locked"));
            return false;
          },
          props: {
            decorations: ({ doc }) => {
              const marks: Decoration[] = [];
              doc.descendants((node, pos) => {
                if (node.attrs.locked !== true) return true;
                marks.push(
                  Decoration.node(pos, pos + node.nodeSize, {
                    class: "rubrel-locked",
                    "aria-description": t("editor.locked"),
                  }),
                );
                return false;
              });
              return DecorationSet.create(doc, marks);
            },
          },
        }),
      ];
    },
  });

const isLocked = ({ editor, block }: Parameters<BlockAction["enabled"]>[0]) =>
  editor.state.doc.nodeAt(block.start)?.attrs.locked === true;

// Locking is for whoever manages templates; the action is in the menu of the others only as a note.
const LOCK: BlockAction = {
  id: "block.lock",
  label: "editor.action.lock",
  describe: (context) => t(isLocked(context) ? "editor.action.unlock" : "editor.action.lock"),
  icon: "lock",
  group: "edit",
  enabled: ({ editor }) =>
    (editor.storage as { lockedBlocks?: { canLock: boolean } }).lockedBlocks?.canLock === true,
  run(context) {
    const { editor, block } = context;
    const node = editor.state.doc.nodeAt(block.start);
    if (!node || !("locked" in node.attrs)) return false;
    const locked = !isLocked(context);
    editor.view.dispatch(editor.state.tr.setNodeMarkup(block.start, undefined, { ...node.attrs, locked }));
    announce(editor, t(locked ? "editor.status.lockedBlock" : "editor.status.unlockedBlock"));
    return true;
  },
};

export const LOCK_BLOCK_ACTIONS: readonly BlockAction[] = [LOCK];
