import type { Editor } from "@tiptap/core";
import { closeHistory } from "@tiptap/pm/history";
import { t } from "../i18n";
import { applyLayout, childBounds, currentLayout, setChildren } from "./container-layout";
import type { BlockRegistry } from "./registry";
import type { BlockLayout, BlockSchema } from "./schema";

const SHARES: Record<string, number> = { "1/4": 1, "1/3": 4 / 3, "1/2": 2, "2/3": 8 / 3, "3/4": 3 };

// A small drawing of the layout: one bar per child, as wide as its share.
function Preview({ layout }: { layout: BlockLayout }) {
  return (
    <span aria-hidden="true" className="rubrel-layout">
      {layout.children.map((props, index) => (
        <span key={index} style={{ flexGrow: SHARES[String(props.width)] ?? 1, flexBasis: 0 }} />
      ))}
    </span>
  );
}

// Number of children and ready-made layouts of a container, derived from its schema
// (x-rubrel.content bounds and x-rubrel.layouts): columns get "Column count" and 50 / 50, 33 / 67…
export function LayoutControls(props: {
  editor: Editor;
  registry: BlockRegistry;
  pos: number;
  schema: BlockSchema;
}) {
  const { editor, registry, pos, schema } = props;
  const bounds = childBounds(schema);
  const container = editor.state.doc.nodeAt(pos);
  if (!bounds || !container) return null;
  const child = registry.get(bounds.type)?.title ?? bounds.type;
  const counts = Array.from({ length: bounds.max - bounds.min + 1 }, (_, i) => bounds.min + i);
  const active = currentLayout(container, schema);
  // Each choice is its own undo step, however quickly editors try several.
  const dispatch = (tr: ReturnType<typeof setChildren>) => tr && editor.view.dispatch(closeHistory(tr));

  return (
    <>
      <fieldset>
        <legend className="rubrel-control-header">{t("editor.inspector.count", { block: child })}</legend>
        <div className="rubrel-picks rubrel-picks-row">
          {counts.map((count) => (
            <button
              key={count}
              type="button"
              className="rubrel-pick"
              aria-pressed={container.childCount === count}
              onClick={() =>
                dispatch(
                  setChildren(
                    editor.state,
                    registry,
                    pos,
                    Array.from({ length: count }, () => ({})),
                  ),
                )
              }
            >
              {count}
            </button>
          ))}
        </div>
      </fieldset>
      {schema["x-rubrel"].layouts && (
        <fieldset>
          <legend className="rubrel-control-header">{t("editor.inspector.layout")}</legend>
          <div className="rubrel-picks">
            {schema["x-rubrel"].layouts.map((layout) => (
              <button
                key={layout.title}
                type="button"
                className="rubrel-pick"
                aria-pressed={active === layout}
                onClick={() => dispatch(applyLayout(editor.state, registry, pos, layout))}
              >
                <Preview layout={layout} />
                {layout.title}
              </button>
            ))}
          </div>
        </fieldset>
      )}
    </>
  );
}
