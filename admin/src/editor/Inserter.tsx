import type { Editor } from "@tiptap/core";
import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { t } from "../i18n";
import { useFloating } from "./floating";
import { insertBlocks, type InsertAt } from "./insert-blocks";
import { blockGroups, filterPatterns, patternGroups, type InserterGroup } from "./inserter-items";
import { lazyModule } from "./lazy-module";
import type { PanelProps } from "./panels";
import type PatternPreview from "./PatternPreview";
import type { BlockRegistry } from "./registry";
import { filterItems, slashItems, type SlashItem } from "./slash-menu";
import { MenuOption } from "./SlashMenu";

// The inserter panel and the quick inserter of the block appender: one lazy chunk, loaded the
// first time either opens. Both list the `/` menu's items (slash-menu.ts), so the three agree.

type Entry = {
  key: string;
  title: string;
  description?: string;
  choose: () => void;
  preview?: ReactNode;
};

// The previews of patterns (PatternPreview.tsx), fetched when the patterns are first listed.
const PREVIEW = lazyModule(() => import("./PatternPreview"));

function Preview(props: ComponentProps<typeof PatternPreview>) {
  const preview = PREVIEW.use();
  return preview ? <preview.default {...props} /> : null;
}

const blockEntries = (
  items: readonly SlashItem[],
  choose: (item: SlashItem) => void,
): InserterGroup<Entry>[] =>
  blockGroups(items).map((group) => ({
    ...group,
    items: group.items.map((item) => ({ ...item, key: item.id, choose: () => choose(item) })),
  }));

// A search box driving a grouped listbox (WAI-ARIA combobox): focus stays in the box, the arrows
// move the active option, Enter chooses it, Escape leaves.
function SearchList(props: {
  label: string;
  empty: string;
  groups: InserterGroup<Entry>[];
  query: string;
  onQuery: (query: string) => void;
  onEscape: () => void;
}) {
  const id = useId();
  const [active, setActive] = useState(0);
  const entries = props.groups.flatMap((group) => group.items);
  const current = Math.min(active, entries.length - 1);
  const optionId = (index: number) => `${id}-option-${index}`;
  const starts = props.groups.map((_, index) =>
    props.groups.slice(0, index).reduce((count, group) => count + group.items.length, 0),
  );

  useEffect(() => {
    document.getElementById(optionId(current))?.scrollIntoView?.({ block: "nearest" });
  });

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if ((event.key === "ArrowDown" || event.key === "ArrowUp") && entries.length > 0) {
      event.preventDefault();
      setActive((current + (event.key === "ArrowDown" ? 1 : -1) + entries.length) % entries.length);
    } else if (event.key === "Enter") {
      event.preventDefault();
      entries[current]?.choose();
    } else if (event.key === "Escape") {
      event.preventDefault();
      props.onEscape();
    }
  };

  return (
    <>
      <input
        type="search"
        role="combobox"
        aria-label={t("editor.inserter.search")}
        aria-expanded="true"
        aria-autocomplete="list"
        aria-controls={`${id}-list`}
        aria-activedescendant={current >= 0 ? optionId(current) : undefined}
        // The inserter opens to search: focus goes to the box, as in Gutenberg.
        autoFocus
        className="rubrel-input"
        placeholder={t("editor.inserter.search")}
        value={props.query}
        onChange={(event) => {
          props.onQuery(event.target.value);
          setActive(0);
        }}
        onKeyDown={onKeyDown}
      />
      {entries.length === 0 && <p className="px-3 py-2 text-muted-foreground">{props.empty}</p>}
      <div
        id={`${id}-list`}
        role="listbox"
        aria-label={props.label}
        hidden={entries.length === 0}
        className="mt-2 max-h-96 min-h-0 overflow-y-auto"
      >
        {props.groups.map((group, index) => (
          <div key={group.id} role="group" aria-label={group.label}>
            <div aria-hidden="true" className="px-3 pt-2 text-sm text-muted-foreground">
              {group.label}
            </div>
            {group.items.map((entry, offset) => (
              <MenuOption
                key={entry.key}
                id={optionId((starts[index] ?? 0) + offset)}
                selected={(starts[index] ?? 0) + offset === current}
                title={entry.title}
                description={entry.description}
                onChoose={entry.choose}
              >
                {entry.preview}
              </MenuOption>
            ))}
          </div>
        ))}
      </div>
    </>
  );
}

const TABS = ["blocks", "patterns"] as const;
type Tab = (typeof TABS)[number];

const tabClass = "rubrel-tab";

// The inserter panel, like Gutenberg's: blocks by category and the theme's patterns, with a search.
// A choice is inserted next to the current block and the panel stays open for the next one.
export default function InserterPanel({ editor, registry, theme, close }: PanelProps) {
  const id = useId();
  const [tab, setTab] = useState<Tab>("blocks");
  const [query, setQuery] = useState("");
  const items = useMemo(() => slashItems(registry), [registry]);
  const loaded = theme();
  const groups =
    tab === "blocks"
      ? blockEntries(filterItems(items, query), (item) => insertBlocks(editor, registry, [item.content]))
      : patternGroups(filterPatterns(registry.patterns(), query)).map((group) => ({
          ...group,
          items: group.items.map((pattern) => ({
            ...pattern,
            key: pattern.name,
            choose: () => insertBlocks(editor, registry, pattern.content),
            preview: loaded && <Preview content={pattern.content} registry={registry} theme={loaded} />,
          })),
        }));

  // Arrow keys move between the tabs and select them (WAI-ARIA tabs, automatic activation).
  const onTabKey = (event: KeyboardEvent<HTMLElement>) => {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    const next = TABS[(TABS.indexOf(tab) + 1) % TABS.length] ?? "blocks";
    setTab(next);
    document.getElementById(`${id}-${next}`)?.focus();
  };

  return (
    <div className="flex flex-col gap-2">
      <div
        role="tablist"
        aria-label={t("editor.inserter.label")}
        className="rubrel-tabs"
        onKeyDown={onTabKey}
      >
        {TABS.map((name) => (
          <button
            key={name}
            type="button"
            role="tab"
            id={`${id}-${name}`}
            aria-selected={tab === name}
            aria-controls={`${id}-panel`}
            tabIndex={tab === name ? 0 : -1}
            className={tabClass}
            onClick={() => setTab(name)}
          >
            {t(name === "blocks" ? "editor.inserter.blocks" : "editor.inserter.patterns")}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${id}-panel`} aria-labelledby={`${id}-${tab}`}>
        <SearchList
          label={t(tab === "blocks" ? "editor.inserter.blocks" : "editor.inserter.patterns")}
          empty={t(tab === "blocks" ? "editor.insert.empty" : "editor.inserter.noPatterns")}
          groups={groups}
          query={query}
          onQuery={setQuery}
          onEscape={close}
        />
      </div>
    </div>
  );
}

// The quick inserter of a block appender: a small dialog under the "+", with a search and the
// blocks; "Browse all" opens the inserter panel. `close(inserted)` returns focus when nothing was.
export function QuickInserter(props: {
  editor: Editor;
  registry: BlockRegistry;
  at: InsertAt;
  // The "+" it opens next to.
  plus: Element;
  close: (inserted: boolean) => void;
  onBrowseAll: () => void;
}) {
  const { editor, registry, at, plus, close } = props;
  const dialog = useRef<HTMLDivElement>(null);
  const [query, setQuery] = useState("");
  const items = useMemo(() => slashItems(registry), [registry]);
  // The "+" may be drawn again or hidden while the dialog is open: it stays where it last was.
  const box = useRef<DOMRect>(undefined);
  useFloating(dialog, () => {
    const now = plus.isConnected ? plus.getBoundingClientRect() : undefined;
    if (now?.width) box.current = now;
    return box.current;
  });

  useEffect(() => {
    const outside = (event: MouseEvent) => {
      if (!dialog.current?.contains(event.target as Node)) close(true);
    };
    document.addEventListener("mousedown", outside);
    return () => document.removeEventListener("mousedown", outside);
  }, [close]);

  return (
    <div
      ref={dialog}
      role="dialog"
      aria-label={t("editor.inserter.add")}
      className="flex w-72 flex-col gap-2 rounded-sm border border-border bg-popover p-2 text-popover-foreground"
    >
      <SearchList
        label={t("editor.inserter.blocks")}
        empty={t("editor.insert.empty")}
        groups={blockEntries(filterItems(items, query), (item) => {
          insertBlocks(editor, registry, [item.content], at);
          close(true);
        })}
        query={query}
        onQuery={setQuery}
        onEscape={() => close(false)}
      />
      <button
        type="button"
        className="self-start rounded-sm border border-input px-3 py-1.5 hover:bg-accent"
        onClick={props.onBrowseAll}
      >
        {t("editor.inserter.browseAll")}
      </button>
    </div>
  );
}
