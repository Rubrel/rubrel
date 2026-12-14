import { Extension } from "@tiptap/core";
import { Plugin } from "@tiptap/pm/state";

// A text that may only be read takes no change, wherever it comes from: an editor that is merely not
// editable still lets the inspector, the block menu and the fields of a theme block change it.
const locked = Extension.create({
  name: "rubrelReadOnly",
  addProseMirrorPlugins: () => [new Plugin({ filterTransaction: (tr) => !tr.docChanged })],
});

export const lockedWhen = (readOnly?: boolean) => (readOnly ? [locked] : []);
