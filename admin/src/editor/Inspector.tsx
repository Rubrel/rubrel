import { Button } from "@/components/ui/button";
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useId, useState, type KeyboardEvent, type ReactNode } from "react";
import { plural, t, type MessageKey } from "../i18n";
import { blockIcon, blockLabel } from "./block-label";
import { editingStarted } from "./current-block";
import { Icon } from "./Icon";
import { FORM } from "./inspector-module";
import { updateAttributes } from "./inspector-update";
import { styleSchema } from "./native-blocks";
import { preloadWhenIdle } from "./lazy-module";
import { locateBlock } from "./move-block";
import { hasSettings, selectedBlock, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";
import { ADVANCED } from "./advanced-module";
import { STYLES } from "./styles-module";
import { STYLE_PANEL_MODULES } from "./style-panels-module";
import type { StylesRuntime } from "./canvas-styles";
import { hasStylesTab } from "./styles/panels";

import { tabForKey } from "./styles/panels";

type Tab = "settings" | "styles";
const TABS: { id: Tab; label: MessageKey; icon: string }[] = [
  { id: "settings", label: "editor.inspector.section", icon: "sliders-horizontal" },
  { id: "styles", label: "editor.inspector.styles", icon: "palette" },
];

const signature = (block: SelectedBlock | null) =>
  block && JSON.stringify([block.pos, block.type, block.parent?.pos, block.children, block.attrs]);
const sameBlock = (a: SelectedBlock | null, b: SelectedBlock | null) => signature(a) === signature(b);

// Settings sidebar of the selected block, like Gutenberg's: one control per schema property. A lazy
// chunk of its own (inspector-module.ts). A block with settings of its own and style features
// (ADR 0042) gets two tabs, Settings and Styles; the style panels are a second lazy chunk, prefetched
// when idle.
export function Inspector({
  id,
  editor,
  registry,
  styles: theme,
  breakpoint,
  onBreakpoint,
  header,
}: {
  id: string;
  editor: Editor;
  registry: BlockRegistry;
  // The theme's styles, once loaded; the Styles tab needs them.
  styles: StylesRuntime | null;
  // The breakpoint the Styles tab edits, and how it changes.
  breakpoint: string;
  onBreakpoint: (name: string) => void;
  // The panel header with its close button (from the top bar's chunk); a plain title without it.
  header?: (title: string, titleId: string, short?: string) => ReactNode | null;
}) {
  // The chosen tab stays while other blocks are selected.
  const [tab, setTab] = useState<Tab>("settings");
  useEffect(() => preloadWhenIdle(STYLES, ...Object.values(STYLE_PANEL_MODULES)), []);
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
  const body =
    !selected || range ? (
      <p className="rubrel-panel-body text-muted-foreground">
        {range ? plural("editor.inspector.range", range) : t("editor.inspector.empty")}
      </p>
    ) : (
      <BlockBody
        editor={editor}
        registry={registry}
        selected={selected}
        theme={theme}
        breakpoint={breakpoint}
        onBreakpoint={onBreakpoint}
        tab={tab}
        onTab={setTab}
      />
    );

  return (
    <aside
      id={id}
      aria-labelledby="rubrel-inspector-title"
      data-region=""
      tabIndex={-1}
      className="rubrel-inspector"
    >
      {header?.(title, "rubrel-inspector-title", shortTitle(selected, range)) ?? (
        <h2 id="rubrel-inspector-title" className="rubrel-panel-header rubrel-panel-title">
          {title}
        </h2>
      )}
      {body}
    </aside>
  );
}

// The block card, the block's settings and styles, then what always ends the sidebar.
function BlockBody(props: {
  editor: Editor;
  registry: BlockRegistry;
  selected: SelectedBlock;
  theme: StylesRuntime | null;
  breakpoint: string;
  onBreakpoint: (name: string) => void;
  tab: Tab;
  onTab: (tab: Tab) => void;
}) {
  const { editor, registry, selected, theme, tab } = props;
  const tabsId = useId();
  const panels = STYLES.use();
  const form = FORM.use();
  const rendered = useRendered(editor, selected.pos);
  const update = (patch: Record<string, unknown>) => updateAttributes(editor, selected, patch);
  // A text block has no settings schema, but declares the styles it takes (native-blocks.ts).
  const schema = styleSchema(registry, selected.type);
  const styled = schema && theme && hasStylesTab(theme.config, schema, selected.type);
  const settings =
    selected.type === "heading" && form ? (
      <form.HeadingSettings editor={editor} selected={selected} />
    ) : (
      hasSettings(selected.schema, rendered) && (
        <div className="rubrel-settings">
          {selected.schema && form && (
            <form.SchemaForm
              editor={editor}
              registry={registry}
              selected={selected}
              schema={selected.schema}
              rendered={rendered}
              config={theme?.config}
            />
          )}
        </div>
      )
    );
  const styles = styled && panels && (
    <div className="rubrel-styles">
      <panels.StylesPanel
        schema={schema}
        block={selected.type}
        config={theme.config}
        breakpoint={props.breakpoint}
        onBreakpoint={props.onBreakpoint}
        attrs={selected.attrs}
        update={update}
        canManage={theme.canManage}
      />
    </div>
  );
  // Tabs only where there is a choice to make: a block with no settings of its own shows its styles
  // at once, and one without styles its settings.
  return (
    <div>
      <BlockCard registry={registry} selected={selected} />
      {styled && settings ? (
        <div>
          <InspectorTabs id={tabsId} tab={tab} onChange={props.onTab} />
          <div role="tabpanel" id={`${tabsId}-panel`} aria-labelledby={`${tabsId}-${tab}`}>
            {tab === "settings" ? settings : styles}
          </div>
        </div>
      ) : (
        settings || styles
      )}
      <InspectorEnd editor={editor} registry={registry} selected={selected} />
    </div>
  );
}

// With one block selected the header says "Block": the card under it says which.
const shortTitle = (selected: SelectedBlock | null, range: number) =>
  selected && !range ? t("editor.inspector.block") : undefined;

// What the sidebar is about: the block's icon, name and what it is.
function BlockCard({ registry, selected }: { registry: BlockRegistry; selected: SelectedBlock }) {
  const { type, attrs, schema } = selected;
  const level = typeof attrs.level === "number" ? attrs.level : null;
  const describe = `editor.describe.${type}` as MessageKey;
  const description = schema ? schema.description : t(describe);
  return (
    <div className="rubrel-block-card">
      <span className="rubrel-about-icon">
        <Icon name={blockIcon(type, registry, level)} size={24} />
      </span>
      <div>
        <p>{blockLabel(type, registry)}</p>
        {description && description !== describe && <p>{description}</p>}
      </div>
    </div>
  );
}

// The Settings and Styles tabs (WAI-ARIA tabs, activated on focus): one tab stop, the arrow keys,
// Home and End move between them. The chosen tab stays while other blocks are selected.
function InspectorTabs({ id, tab, onChange }: { id: string; tab: Tab; onChange: (tab: Tab) => void }) {
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const target = tabForKey(TABS, tab, event.key);
    if (!target) return;
    event.preventDefault();
    onChange(target);
    document.getElementById(`${id}-${target}`)?.focus();
  };
  return (
    <div role="tablist" aria-label={t("editor.inspector.tabs")} className="rubrel-tabs" onKeyDown={onKeyDown}>
      {TABS.map((item) => (
        <button
          key={item.id}
          id={`${id}-${item.id}`}
          type="button"
          role="tab"
          aria-selected={tab === item.id}
          aria-controls={`${id}-panel`}
          tabIndex={tab === item.id ? 0 : -1}
          className="rubrel-tab"
          onClick={() => onChange(item.id)}
        >
          <Icon name={item.icon} size={16} />
          {t(item.label)}
        </button>
      ))}
    </div>
  );
}

// What ends the sidebar, whatever the tab: the way back to the parent block, then Advanced.
function InspectorEnd(props: { editor: Editor; registry: BlockRegistry; selected: SelectedBlock }) {
  const { editor, selected } = props;
  const parent = selected.parent;
  const advanced = ADVANCED.use();
  return (
    <div className="rubrel-inspector-end">
      {parent && (
        <Button
          variant="outline"
          type="button"
          className="rubrel-parent"
          onClick={() => editor.chain().focus().setNodeSelection(parent.pos).run()}
        >
          <Icon name="corner-left-up" size={16} />
          {t("editor.inspector.parent", { block: parent.schema.title })}
        </Button>
      )}
      {advanced && <advanced.AdvancedSection {...props} />}
    </div>
  );
}

// Whether the theme renders the selected block in the canvas: the props typed there then leave the
// form (ADR 0040).
const useRendered = (editor: Editor, pos: number) =>
  useEditorState({
    editor,
    selector: ({ editor: current }) =>
      (current.view.nodeDOM(pos) as HTMLElement | null)?.classList?.contains("rubrel-block-rendered") ===
      true,
  });
