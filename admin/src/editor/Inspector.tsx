import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { plural, t } from "../i18n";
import { blockLabel } from "./block-label";
import { editingStarted } from "./current-block";
import { CONTROLS } from "./controls-module";
import { locateBlock } from "./move-block";
import { selectedBlock, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";

const signature = (block: SelectedBlock | null) =>
  block && JSON.stringify([block.pos, block.type, block.parent?.pos, block.children, block.attrs]);
const sameBlock = (a: SelectedBlock | null, b: SelectedBlock | null) => signature(a) === signature(b);

// Settings sidebar of the selected block, like Gutenberg's: one control per schema property.
// The frame (heading, empty state) is in the editor chunk, so the sidebar never jumps; the form
// comes from the lazy controls chunk, preloaded while the editor is idle.
export function Inspector({ id, editor, registry }: { id: string; editor: Editor; registry: BlockRegistry }) {
  const controls = CONTROLS.use();
  const selected = useEditorState({
    editor,
    selector: ({ editor: current }) =>
      editingStarted(current.state) ? selectedBlock(current.state, registry) : null,
    equalityFn: sameBlock,
  });

  // Several blocks selected: their settings differ, so none are shown (as in Gutenberg).
  const range = useEditorState({
    editor,
    selector: ({ editor: current }) =>
      editingStarted(current.state) ? (locateBlock(current.state, registry)?.count ?? 0) : 0,
  });
  const title =
    selected && !range
      ? t("editor.inspector.for", { block: blockLabel(selected.type, registry) })
      : t("editor.inspector.title");
  let body;
  if (!selected || range) {
    body = (
      <p className="mt-3 text-muted-foreground">
        {range ? plural("editor.inspector.range", range) : t("editor.inspector.empty")}
      </p>
    );
  } else {
    const parent = selected.parent;
    body = (
      <div className="mt-3 flex flex-col items-stretch gap-4">
        {selected.schema ? (
          controls && (
            <controls.SchemaForm
              editor={editor}
              registry={registry}
              selected={selected}
              schema={selected.schema}
            />
          )
        ) : (
          <p className="text-muted-foreground">
            {t("editor.inspector.none", { block: blockLabel(selected.type, registry) })}
          </p>
        )}
        {parent && (
          <button
            type="button"
            className="self-start rounded-sm border border-input px-3 py-1.5 hover:bg-accent"
            onClick={() => editor.chain().focus().setNodeSelection(parent.pos).run()}
          >
            {t("editor.inspector.parent", { block: parent.schema.title })}
          </button>
        )}
      </div>
    );
  }

  return (
    <aside id={id} aria-labelledby="rubrel-inspector-title" className="rubrel-inspector">
      <h2 id="rubrel-inspector-title" className="font-semibold">
        {title}
      </h2>
      {body}
    </aside>
  );
}
