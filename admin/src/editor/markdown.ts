import type { Editor } from "@tiptap/core";
import { MarkdownManager } from "@tiptap/markdown";

// Entry of the lazy Markdown chunk (markdown-module.ts): the parser (marked) and the serializer are
// only needed when blocks are copied or Markdown is pasted, so they stay out of the editor chunk.

const managers = new WeakMap<Editor, MarkdownManager>();

// The Markdown manager of an editor, built once from its extensions, as Tiptap's Markdown extension
// would build it.
export function markdownOf(editor: Editor): MarkdownManager {
  let manager = managers.get(editor);
  if (!manager) {
    manager = new MarkdownManager({ extensions: editor.extensionManager.baseExtensions });
    managers.set(editor, manager);
  }
  return manager;
}
