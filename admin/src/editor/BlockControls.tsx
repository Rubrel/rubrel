import type { Editor } from "@tiptap/core";
import { closeHistory } from "@tiptap/pm/history";
import { useEditorState } from "@tiptap/react";
import { t, type MessageKey } from "../i18n";
import { Icon } from "./Icon";
import { HEADING_LABELS, setTextLevel } from "./keyboard-parity";
import { locateBlock } from "./move-block";
import type { BlockRegistry } from "./registry";
import { tableAt } from "./table";
import { COLUMNS, ROWS } from "./table-actions";
import { TextControls } from "./TextControls";
import { ToolbarMenu } from "./ToolbarMenu";
import { words } from "./words";

// The controls of the block toolbar that belong to one kind of block (K6): the level of a heading,
// the type and depth of a list, the rows and columns of a table. A lazy chunk with the other
// controls, so the toolbar's frame in the editor chunk stays as it is.
const w = words({
  level: "Change level",
  list: "List",
  bullet: "Unordered list",
  ordered: "Ordered list",
  indent: "Indent",
  outdent: "Outdent",
  table: "Table options",
});

const buttonClass =
  "flex size-8 items-center justify-center rounded-sm text-foreground hover:bg-accent aria-pressed:bg-accent aria-disabled:opacity-40";

function Button(props: {
  label: string;
  pressed?: boolean;
  disabled?: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      className={buttonClass}
      aria-label={props.label}
      title={props.label}
      aria-pressed={props.pressed}
      aria-disabled={props.disabled || undefined}
      // Keep the editor's selection: lists act on it.
      onMouseDown={(event) => event.preventDefault()}
      onClick={() => !props.disabled && props.onClick()}
    >
      {props.children}
    </button>
  );
}

// An indent glyph of our own: the lines of a list and an arrow into (or out of) the margin.
function Depth({ out }: { out: boolean }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 20 20"
      className="size-4"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
    >
      <path d="M8 5h9M8 10h9M8 15h9" />
      <path d={out ? "M5 7 2 10l3 3" : "M2 7l3 3-3 3"} />
    </svg>
  );
}

type State = {
  type: string;
  level: number | null;
  list: "bulletList" | "orderedList" | null;
  indent: boolean;
  outdent: boolean;
  table: boolean;
};

function listDepth(editor: Editor): number {
  const { $from } = editor.state.selection;
  let depth = 0;
  for (let level = $from.depth; level > 0; level--)
    depth += $from.node(level).type.name === "listItem" ? 1 : 0;
  return depth;
}

function BlockControls({ editor, registry }: { editor: Editor; registry: BlockRegistry }) {
  const state = useEditorState({
    editor,
    selector: ({ editor: current }): State | null => {
      const block = locateBlock(current.state, registry);
      const node = block && !block.count ? current.state.doc.nodeAt(block.start) : null;
      if (!node) return null;
      const list = (["bulletList", "orderedList"] as const).find((name) => current.isActive(name)) ?? null;
      return {
        type: node.type.name,
        level: typeof node.attrs.level === "number" ? node.attrs.level : null,
        list,
        indent: list !== null && current.can().sinkListItem("listItem"),
        // Only out of a nested list: from the first level, Tiptap would lift the item out of the
        // list altogether, which is the list type button's job.
        outdent: listDepth(current) > 1 && current.can().liftListItem("listItem"),
        table: tableAt(current.state) !== null,
      };
    },
    equalityFn: (a, b) => JSON.stringify(a) === JSON.stringify(b),
  });
  if (!state) return null;
  if (state.type === "heading" && state.level !== null) {
    const { level } = state;
    return (
      <ToolbarMenu
        // The visible text starts the name (WCAG 2.5.3).
        label={`H${level}, ${w("level").toLowerCase()}`}
        kind="radio"
        items={() =>
          HEADING_LABELS.map((label, index) => ({
            id: label,
            label: t(label),
            checked: level === index + 1,
            onSelect: () => setTextLevel(editor, registry, index + 1, label),
          }))
        }
      >
        <span aria-hidden="true" className="px-0.5 text-sm font-medium">
          H{level}
        </span>
      </ToolbarMenu>
    );
  }
  if (state.list) {
    const toggle = (name: "bulletList" | "orderedList") => () =>
      editor.chain().focus()[name === "bulletList" ? "toggleBulletList" : "toggleOrderedList"]().run();
    return (
      <div role="group" aria-label={w("list")} className="flex items-center">
        <Button label={w("bullet")} pressed={state.list === "bulletList"} onClick={toggle("bulletList")}>
          <Icon name="list" size={18} />
        </Button>
        <Button label={w("ordered")} pressed={state.list === "orderedList"} onClick={toggle("orderedList")}>
          <Icon name="list-ordered" size={18} />
        </Button>
        <Button
          label={w("outdent")}
          disabled={!state.outdent}
          onClick={() => editor.chain().focus().liftListItem("listItem").run()}
        >
          <Depth out />
        </Button>
        <Button
          label={w("indent")}
          disabled={!state.indent}
          onClick={() => editor.chain().focus().sinkListItem("listItem").run()}
        >
          <Depth out={false} />
        </Button>
      </div>
    );
  }
  if (state.table) {
    return (
      <ToolbarMenu
        label={w("table")}
        kind="checkbox"
        bare
        items={() =>
          [...ROWS, ...COLUMNS]
            .filter(({ run }) => run(editor.state) !== null)
            .map(({ key, run }) => ({
              id: key,
              label: t(key as MessageKey),
              action: true,
              onSelect: () => {
                const tr = run(editor.state);
                if (tr) editor.view.dispatch(closeHistory(tr));
              },
            }))
        }
      >
        <Icon name="table" size={18} />
      </ToolbarMenu>
    );
  }
  return null;
}

// What the toolbar shows for the block, then for its text.
export function BlockAndTextControls(props: { editor: Editor; registry: BlockRegistry }) {
  return (
    <>
      <BlockControls {...props} />
      <TextControls {...props} />
    </>
  );
}
