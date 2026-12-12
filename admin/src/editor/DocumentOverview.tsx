import type { Editor } from "@tiptap/core";
import type { EditorState } from "@tiptap/pm/state";
import {
  lazy,
  Suspense,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { t } from "../i18n";
import { blocksOfRange, selectedBlockRange } from "./block-range";
import { changesTextOnly, deriveBlockTree, keyOf, structureKey, type TreeNode } from "./document-tree";
import { ListView } from "./ListView";
import { locateBlock } from "./move-block";
import type { PanelProps } from "./panels";
import type { BlockRegistry } from "./registry";

// Excerpts, outline and counts refresh at most this often while typing: they are not worth a
// frame of input latency on a long page.
const TEXT_REFRESH_MS = 300;

function keyAt(state: EditorState, pos: number): string {
  const $pos = state.doc.resolve(pos);
  const path = Array.from({ length: $pos.depth + 1 }, (_, depth) => $pos.index(depth));
  return keyOf(state.doc.nodeAt(pos)?.attrs.id, path);
}

// Keys of the selected blocks, space separated so React can compare them as one string.
function selectedKeys(state: EditorState, registry: BlockRegistry): string {
  const range = selectedBlockRange(state, registry);
  if (range)
    return blocksOfRange(range)
      .map(({ pos }) => keyAt(state, pos))
      .join(" ");
  const block = locateBlock(state, registry);
  return block ? keyAt(state, block.start) : "";
}

export type Overview = { tree: TreeNode[]; textVersion: number; selected: string };

// Follows the editor at the cost of a few comparisons per keystroke: the tree is derived again
// only when the structure changes, text-dependent views refresh at most every TEXT_REFRESH_MS, and
// the selected rows update when the selected blocks change.
function useOverview(editor: Editor, registry: BlockRegistry): Overview {
  const [tree, setTree] = useState(() => deriveBlockTree(editor.state.doc, registry));
  const [textVersion, setTextVersion] = useState(0);
  const [selected, setSelected] = useState(() => selectedKeys(editor.state, registry));
  useEffect(() => {
    let key = structureKey(editor.state.doc, registry);
    let timer: ReturnType<typeof setTimeout> | undefined;
    const onTransaction = (event: {
      transaction: EditorState["tr"];
      appendedTransactions: EditorState["tr"][];
    }) => {
      const steps = [event.transaction, ...event.appendedTransactions];
      if (steps.some((tr) => tr.docChanged)) {
        if (!steps.every(changesTextOnly)) {
          const next = structureKey(editor.state.doc, registry);
          if (next !== key) {
            key = next;
            setTree(deriveBlockTree(editor.state.doc, registry));
          }
        }
        timer ??= setTimeout(() => {
          timer = undefined;
          setTextVersion((version) => version + 1);
        }, TEXT_REFRESH_MS);
      }
      setSelected(selectedKeys(editor.state, registry));
    };
    editor.on("transaction", onTransaction);
    return () => {
      editor.off("transaction", onTransaction);
      clearTimeout(timer);
    };
  }, [editor, registry]);
  return { tree, textVersion, selected };
}

// The outline and its figures are a chunk of their own, fetched with the tab's first opening.
const Outline = lazy(() => import("./Outline"));

const TABS = [
  { id: "list", label: "editor.overview.listView" },
  { id: "outline", label: "editor.overview.outline" },
] as const;

// Gutenberg's document overview: the list view (block tree) and the outline (headings, counts),
// in WAI-ARIA tabs. A lazy chunk, loaded when the panel first opens.
export default function DocumentOverview({ editor, registry, openBlockMenu }: PanelProps) {
  const overview = useOverview(editor, registry);
  const [tab, setTab] = useState<(typeof TABS)[number]["id"]>("list");
  const base = useId();
  const root = useRef<HTMLDivElement>(null);
  // Opening the panel takes focus to the current block's row, as in Gutenberg.
  useEffect(() => {
    root.current?.querySelector<HTMLElement>('[role="treeitem"][tabindex="0"]')?.focus();
  }, []);
  // Closing the panel (its shortcut, the top bar) with focus inside it gives focus back to the text.
  useLayoutEffect(() => {
    const element = root.current;
    return () => {
      if (element?.contains(document.activeElement) && !editor.isDestroyed) editor.commands.focus();
    };
  }, [editor]);
  const onTabKey = (event: KeyboardEvent<HTMLDivElement>) => {
    const index = TABS.findIndex((item) => item.id === tab);
    const next =
      event.key === "ArrowRight" || event.key === "ArrowLeft"
        ? (index + (event.key === "ArrowRight" ? 1 : TABS.length - 1)) % TABS.length
        : event.key === "Home"
          ? 0
          : event.key === "End"
            ? TABS.length - 1
            : -1;
    const target = TABS[next];
    if (!target) return;
    event.preventDefault();
    setTab(target.id);
    document.getElementById(`${base}-tab-${target.id}`)?.focus();
  };
  return (
    <div ref={root} className="flex flex-col gap-3">
      <div
        role="tablist"
        aria-label={t("editor.overview.panel")}
        className="rubrel-tabs"
        onKeyDown={onTabKey}
      >
        {TABS.map((item) => (
          <button
            key={item.id}
            id={`${base}-tab-${item.id}`}
            type="button"
            role="tab"
            aria-selected={tab === item.id}
            aria-controls={`${base}-panel-${item.id}`}
            tabIndex={tab === item.id ? 0 : -1}
            className="rubrel-tab"
            onClick={() => setTab(item.id)}
          >
            {t(item.label)}
          </button>
        ))}
      </div>
      {TABS.map((item) => (
        <div
          key={item.id}
          id={`${base}-panel-${item.id}`}
          role="tabpanel"
          aria-labelledby={`${base}-tab-${item.id}`}
          hidden={tab !== item.id}
          tabIndex={item.id === "outline" ? 0 : undefined}
        >
          {tab === item.id &&
            (item.id === "list" ? (
              <ListView
                editor={editor}
                registry={registry}
                overview={overview}
                openBlockMenu={openBlockMenu}
              />
            ) : (
              <Suspense fallback={<p className="text-muted-foreground">{t("editor.loading")}</p>}>
                <Outline editor={editor} registry={registry} textVersion={overview.textVersion} />
              </Suspense>
            ))}
        </div>
      ))}
    </div>
  );
}
