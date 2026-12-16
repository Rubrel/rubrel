import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import type { Editor } from "@tiptap/core";
import { useEffect, useMemo, useRef, useState } from "react";
import { t } from "../i18n";
import { useFloating } from "./floating";
import { Icon } from "./Icon";
import { EXTRAS, PATTERNS } from "./inserter-module";
import { insertBlocks, type InsertAt } from "./insert-blocks";
import type { BlockEntry } from "./most-used";
import { blockGroups, type InserterGroup } from "./inserter-items";
import type { PanelProps } from "./panels";
import type { BlockRegistry } from "./registry";
import { filterItems, slashItems, type SlashItem } from "./slash-menu";
import { SearchList } from "./SearchList";

// The inserter panel and the quick inserter of the block appender: one lazy chunk, loaded the
// first time either opens. Both list the `/` menu's items (slash-menu.ts), so the three agree.

// The Patterns tab, with its previews: fetched when first opened.

const blockEntries = (
  items: readonly SlashItem[],
  choose: (item: SlashItem) => void,
): InserterGroup<BlockEntry>[] =>
  blockGroups(items).map((group) => ({
    ...group,
    items: group.items.map((item) => ({
      ...item,
      key: item.id,
      choose: () => choose(item),
    })),
  }));

const TABS = ["blocks", "patterns"] as const;
type Tab = (typeof TABS)[number];

const TAB_ICONS: Record<Tab, string> = { blocks: "layout-grid", patterns: "layout-template" };

// The inserter panel, like Gutenberg's: blocks by category and the theme's patterns, with a search.
// A choice is inserted next to the current block and the panel stays open for the next one.
export default function InserterPanel({ editor, registry, theme, styles, close }: PanelProps) {
  const [tab, setTab] = useState<Tab>("blocks");
  const [query, setQuery] = useState("");
  // The box takes focus as the panel opens; after a tab change, focus stays on the tabs.
  const [opening, setOpening] = useState(true);
  const items = useMemo(() => slashItems(registry), [registry]);
  const patterns = PATTERNS.use();
  // The most used blocks and dragging, from their chunk (loaded with this one).
  const extras = EXTRAS.use();
  const decorate = (groups: InserterGroup<BlockEntry>[], draggable: boolean) =>
    extras ? extras.decorate(editor, groups, query, draggable) : groups;
  return (
    <div className="rubrel-inserter" data-tab={tab}>
      <Tabs
        className="rubrel-tab-panel"
        value={tab}
        onValueChange={(next: Tab) => {
          setTab(next);
          setOpening(false);
        }}
      >
        <TabsList aria-label={t("editor.inserter.label")} className="shrink-0">
          {TABS.map((name) => (
            <TabsTrigger key={name} value={name}>
              <Icon name={TAB_ICONS[name]} size={16} />
              {t(name === "blocks" ? "editor.inserter.blocks" : "editor.inserter.patterns")}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value={tab} tabIndex={-1} className="rubrel-tab-panel">
          {tab === "blocks" ? (
            <SearchList
              label={t("editor.inserter.blocks")}
              empty={t("editor.insert.empty")}
              variant="tile"
              autoFocus={opening}
              groups={decorate(
                blockEntries(filterItems(items, query), (item) =>
                  insertBlocks(editor, registry, [item.content]),
                ),
                true,
              )}
              query={query}
              onQuery={setQuery}
              onEscape={close}
            />
          ) : (
            patterns && (
              <patterns.default
                drag={(pattern) => extras?.dragFromInserter(editor, pattern.content)}
                registry={registry}
                theme={theme()}
                styles={styles}
                insert={(pattern) => insertBlocks(editor, registry, pattern.content)}
                onEscape={close}
              />
            )
          )}
        </TabsContent>
      </Tabs>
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
      className="rubrel-popup rubrel-quick"
    >
      <SearchList
        label={t("editor.inserter.blocks")}
        empty={t("editor.insert.empty")}
        variant="tile"
        autoFocus
        groups={(EXTRAS.get()?.decorate ?? ((_editor, groups) => groups))(
          editor,
          blockEntries(filterItems(items, query), (item) => {
            insertBlocks(editor, registry, [item.content], at);
            close(true);
          }),
          query,
          false,
        )}
        query={query}
        onQuery={setQuery}
        onEscape={() => close(false)}
      />
      <Button variant="outline" type="button" onClick={props.onBrowseAll}>
        {t("editor.inserter.browseAll")}
      </Button>
    </div>
  );
}
