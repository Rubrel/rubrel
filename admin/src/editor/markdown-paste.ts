import { Extension, type Editor } from "@tiptap/core";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { MARKDOWN } from "./markdown-module";

// Plain text that starts like Markdown structure, or carries inline Markdown, is parsed on paste.
// Rich clipboard content (text/html) keeps the default paste: it already has structure.
const MARKDOWN_HINT = /^(#{1,6}\s|[-*+]\s|\d+\.\s|>\s|```)|\*\*[^*]+\*\*|\[[^\]]+\]\([^)]+\)/m;

export function looksLikeMarkdown(text: string): boolean {
  return MARKDOWN_HINT.test(text);
}

function insertMarkdown(editor: Editor, text: string, module: ReturnType<typeof MARKDOWN.get>) {
  if (editor.isDestroyed) return;
  // Without the parser (its chunk failed to load), the text goes in as typed.
  const content = module ? module.markdownOf(editor).parse(text) : text;
  editor.commands.insertContent(content);
}

export const MarkdownPaste = Extension.create({
  name: "markdownPaste",

  addProseMirrorPlugins() {
    const editor = this.editor;
    return [
      new Plugin({
        key: new PluginKey("markdownPaste"),
        props: {
          handlePaste(_view, event) {
            const data = event.clipboardData;
            if (!data || data.types.includes("text/html")) {
              return false;
            }
            const text = data.getData("text/plain");
            if (!looksLikeMarkdown(text)) {
              return false;
            }
            // The parser is preloaded when the editor is idle; a paste that comes first waits for it.
            const loaded = MARKDOWN.get();
            if (loaded) {
              insertMarkdown(editor, text, loaded);
            } else {
              MARKDOWN.load().then(
                (module) => insertMarkdown(editor, text, module),
                () => insertMarkdown(editor, text, undefined),
              );
            }
            return true;
          },
        },
      }),
    ];
  },
});
