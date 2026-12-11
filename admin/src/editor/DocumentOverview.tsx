import type { Editor } from "@tiptap/core";
import { TextSelection, type EditorState } from "@tiptap/pm/state";
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { t } from "../i18n";
import { blocksOfRange, selectedBlockRange } from "./block-range";
import { documentCounts, headingOutline, headingPos } from "./document-stats";
import { changesTextOnly, countBlocks, deriveBlockTree, structureKey, type TreeNode } from "./document-tree";
import { ListView } from "./ListView";
import { locateBlock } from "./move-block";
import type { PanelProps } from "./panels";
import type { BlockRegistry } from "./registry";

// Excerpts, outline and counts refresh at most this often while typing: they are not worth a
// frame of input latency on a long page.
const TEXT_REFRESH_MS = 300;

function keyAt(state: EditorState, pos: number): string {
  const node = state.doc.nodeAt(pos);
  if (typeof node?.attrs.id === "string" && node.attrs.id !== "") return node.attrs.id;
  const $pos = state.doc.resolve(pos);
  const path = Array.from({ length: $pos.depth + 1 }, (_, depth) => $pos.index(depth));
  return `@${path.join(".")}`;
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

function Outline({
  editor,
  registry,
  textVersion,
}: {
  editor: Editor;
  registry: BlockRegistry;
  textVersion: number;
}) {
  const { headings, counts, blocks } = useMemo(
    () => {
      const doc = editor.state.doc;
      return {
        headings: headingOutline(doc),
        counts: documentCounts(doc),
        blocks: countBlocks(doc, registry),
      };
    },
    // textVersion: recomputed when the document changed (throttled while typing).
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [editor, registry, textVersion],
  );
  const select = (index: number) => {
    const pos = headingPos(editor.state.doc, index);
    const node = pos === null ? null : editor.state.doc.nodeAt(pos);
    if (pos === null || !node) return;
    const end = TextSelection.create(editor.state.doc, pos + node.nodeSize - 1);
    editor.view.dispatch(editor.state.tr.setSelection(end).scrollIntoView());
    editor.commands.focus();
  };
  const figures: [string, string | number][] = [
    [t("editor.stats.words"), counts.words],
    [t("editor.stats.characters"), counts.characters],
    [t("editor.stats.blocks"), blocks],
    [
      t("editor.stats.readingTime"),
      counts.readingMinutes < 1
        ? t("editor.stats.underAMinute")
        : t("editor.stats.minutes", { count: counts.readingMinutes }),
    ],
  ];
  return (
    <div className="flex flex-col gap-3">
      <dl aria-label={t("editor.stats.label")} className="grid grid-cols-2 gap-x-3 gap-y-1 text-sm">
        {figures.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-end tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
      <h3 className="text-sm font-medium">{t("editor.outline.headings")}</h3>
      {headings.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("editor.outline.empty")}</p>
      ) : (
        <ol className="flex flex-col text-sm">
          {headings.map((heading, index) => (
            <li key={index} style={{ paddingInlineStart: `${(heading.level - 1) * 0.75}rem` }}>
              <button
                type="button"
                className="flex w-full items-baseline gap-2 rounded-sm px-1 py-0.5 text-start hover:bg-accent"
                onClick={() => select(index)}
              >
                <span className="text-muted-foreground">
                  {t("editor.outline.level", { level: heading.level })}
                </span>
                <span className="min-w-0 flex-1 truncate">
                  {heading.text || t("editor.outline.emptyHeading")}
                </span>
              </button>
              {heading.skipped && <p className="px-1 text-sm text-warning">{t("editor.outline.skipped")}</p>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

const TABS = [
  { id: "list", label: "editor.overview.listView" },
  { id: "outline", label: "editor.overview.outline" },
] as const;

// Gutenberg's document overview: the list view (block tree) and the outline (headings, counts),
// in WAI-ARIA tabs. A lazy chunk, loaded when the panel first opens.
export default function DocumentOverview({ editor, registry, close, openBlockMenu }: PanelProps) {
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
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-sm font-medium">{t("editor.overview.panel")}</h2>
        <button
          type="button"
          className="flex size-8 items-center justify-center rounded-sm hover:bg-accent"
          aria-label={t("editor.overview.close")}
          title={t("editor.overview.close")}
          onClick={close}
        >
          <span aria-hidden="true">×</span>
        </button>
      </div>
      <div role="tablist" aria-label={t("editor.overview.panel")} className="flex gap-1" onKeyDown={onTabKey}>
        {TABS.map((item) => (
          <button
            key={item.id}
            id={`${base}-tab-${item.id}`}
            type="button"
            role="tab"
            aria-selected={tab === item.id}
            aria-controls={`${base}-panel-${item.id}`}
            tabIndex={tab === item.id ? 0 : -1}
            className="rounded-sm px-2 py-1 text-sm hover:bg-accent aria-selected:bg-accent aria-selected:font-medium"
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
              <Outline editor={editor} registry={registry} textVersion={overview.textVersion} />
            ))}
        </div>
      ))}
    </div>
  );
}
