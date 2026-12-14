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
import { selectedBlock, type SelectedBlock } from "./inspector-fields";
import type { BlockRegistry } from "./registry";
import type { StylesConfig } from "./styles/config";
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
// chunk of its own (inspector-module.ts). A block with style features (ADR 0042) gets two tabs,
// Settings and Styles; the Styles tab's panels are a second lazy chunk, prefetched when idle.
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
  const [tab, setTab] = useState<Tab>("settings");
  const tabsId = useId();
  const panels = STYLES.use();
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
  let body;
  if (!selected || range) {
    body = (
      <p className="rubrel-panel-body text-muted-foreground">
        {range ? plural("editor.inspector.range", range) : t("editor.inspector.empty")}
      </p>
    );
  } else {
    const update = (patch: Record<string, unknown>) => updateAttributes(editor, selected, patch);
    const settings = (
      <SettingsSection editor={editor} registry={registry} selected={selected} config={theme?.config} />
    );
    // A text block has no settings schema, but declares the styles it takes (native-blocks.ts).
    const schema = styleSchema(registry, selected.type);
    const styled = schema && theme && hasStylesTab(theme.config, schema, selected.type);
    const tabs = styled ? (
      <div>
        <InspectorTabs id={tabsId} tab={tab} onChange={setTab} />
        <div role="tabpanel" id={`${tabsId}-panel`} aria-labelledby={`${tabsId}-${tab}`}>
          {tab === "settings"
            ? settings
            : panels && (
                <panels.StylesPanel
                  schema={schema}
                  block={selected.type}
                  config={theme.config}
                  breakpoint={breakpoint}
                  onBreakpoint={onBreakpoint}
                  attrs={selected.attrs}
                  update={update}
                  canManage={theme.canManage}
                />
              )}
        </div>
      </div>
    ) : (
      settings
    );
    body = (
      <div>
        <BlockCard registry={registry} selected={selected} />
        {tabs}
      </div>
    );
  }

  return (
    <aside id={id} aria-labelledby="rubrel-inspector-title" className="rubrel-inspector">
      {header?.(title, "rubrel-inspector-title", shortTitle(selected, range)) ?? (
        <h2 id="rubrel-inspector-title" className="rubrel-panel-header rubrel-panel-title">
          {title}
        </h2>
      )}
      {body}
    </aside>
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

// The Settings tab: the schema form, then the way back to the parent block.
function SettingsSection(props: {
  editor: Editor;
  registry: BlockRegistry;
  selected: SelectedBlock;
  config: StylesConfig | undefined;
}) {
  const { editor, registry, selected, config } = props;
  const parent = selected.parent;
  const advanced = ADVANCED.use();
  const form = FORM.use();
  return (
    <div className="rubrel-settings">
      {selected.schema && form && (
        <form.SchemaForm
          editor={editor}
          registry={registry}
          selected={selected}
          schema={selected.schema}
          config={config}
        />
      )}
      {advanced && <advanced.AdvancedSection editor={editor} registry={registry} selected={selected} />}
      {parent && (
        <button
          type="button"
          className="rubrel-button-secondary rubrel-parent"
          onClick={() => editor.chain().focus().setNodeSelection(parent.pos).run()}
        >
          <Icon name="corner-left-up" size={16} />
          {t("editor.inspector.parent", { block: parent.schema.title })}
        </button>
      )}
    </div>
  );
}
