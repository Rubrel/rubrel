import type { Editor, JSONContent } from "@tiptap/core";
import { EditorContent, useEditor } from "@tiptap/react";
import {
  lazy,
  Suspense,
  use,
  useEffect,
  useEffectEvent,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import {
  actionShortcuts,
  blockActionsExtension,
  CORE_BLOCK_ACTIONS,
  createBlockActions,
  matchesShortcut,
} from "./block-actions";
import { blockClipboardExtension, CLIPBOARD_BLOCK_ACTIONS } from "./block-clipboard";
import { useBlockContextMenu } from "./block-context-menu";
import { StatusLine } from "./StatusLine";
import { BlockContextMenu } from "./BlockMenu";
import { BlockPath, BlockToolbar } from "./BlockToolbar";
import { blockRangeExtension, RANGE_BLOCK_ACTIONS } from "./block-range";
import { Appender } from "./BlockAppender";
import { appenderExtension } from "./block-appender";
import { containerSelectExtension } from "./container-select";
import { blockDragExtension } from "./drag-block";
import { blockSelectExtensions } from "./block-select";
import { goToRegion, regionAttributes, regionStep } from "./regions";
import { canvasStylesExtension, createStyleSource, type StyleSource } from "./canvas-styles";
import { useThemeStyles } from "./use-theme-styles";
import { createThemeViews } from "./theme-views";
import { useThemeCanvas } from "./use-theme-canvas";
import { CONTROLS } from "./controls-module";
import "./editor.css";
import "./panels.css";
import { ICONS } from "./icon-module";
import { currentBlockExtension } from "./current-block";
import { blockTypes, editingExtensions } from "./extensions";
import { FormatToolbar } from "./FormatToolbar";
import { Formatting } from "./formatting";
import { ENTRY_SHORTCUT, SETTINGS_SHORTCUT } from "./editor-chords";
import { useSide, type Side } from "./use-side";
import { keyboardParityExtension } from "./keyboard-parity";
import { mediaExtension } from "./media";
import { preloadWhenIdle } from "./lazy-module";
import { MARKDOWN } from "./markdown-module";
import { moveBlockExtension } from "./move-block";
import { INSPECTOR } from "./inspector-module";
import { PANELS } from "./panels";
import { lockedWhen } from "./read-only";
import { SidePanel } from "./SidePanel";
import { createMenuStore, slashMenu } from "./slash-menu";
import { SlashMenu } from "./SlashMenu";
import { TOP_BAR } from "./top-bar-module";
import { preferences as currentPreferences, usePreferences, type Preferences } from "./preferences";
import type { View } from "./ModeItems";
import type { BlockRegistry } from "./registry";
import type { BlockDocument, BlockEditorProps } from "./types";
// Lot A: block actions menu, transforms and the keyboard shortcuts help.
import { t } from "../i18n";
import { EDIT_BLOCK_ACTIONS } from "./block-edit";
import { GROUP_BLOCK_ACTIONS } from "./block-group";
import { lockedBlocks, LOCK_BLOCK_ACTIONS } from "./locked-blocks";
import { STYLE_BLOCK_ACTIONS } from "./style-actions";
import { TRANSFORM_BLOCK_ACTIONS } from "./block-transform";
import { shortcutsHelpExtension } from "./shortcuts-help";
import { ShortcutsHelp } from "./ShortcutsHelp";

// Block actions of the editor, one list per feature (block-actions.ts explains the model).
const ACTIONS = [
  ...CORE_BLOCK_ACTIONS,
  ...RANGE_BLOCK_ACTIONS,
  ...CLIPBOARD_BLOCK_ACTIONS,
  ...EDIT_BLOCK_ACTIONS,
  ...STYLE_BLOCK_ACTIONS,
  ...GROUP_BLOCK_ACTIONS,
  ...LOCK_BLOCK_ACTIONS,
  ...TRANSFORM_BLOCK_ACTIONS,
];

const HISTORY: [string, (editor: Editor) => boolean][] = [
  ["Mod-z", (editor) => editor.commands.undo()],
  ["Mod-Shift-z", (editor) => editor.commands.redo()],
];

// The top bar is a chunk of its own, fetched as soon as the editor's arrives; the editor waits for
// it (use() suspends under LazyBlockEditor's fallback), so the bar never pops in late. Should it
// fail to load, the editor shows without it and the next render tries again.
const topBarLoading = TOP_BAR.load().catch(() => undefined);
// The inspector is open by default where it fits: its chunk is fetched with the top bar's, and its
// frame holds the place until it arrives (a failed load is tried again at the next render).
void INSPECTOR.load().catch(() => undefined);

// A panel's header with its close button, from the top bar's chunk (none while it is missing).
function panelHeader(
  topBar: ReturnType<typeof TOP_BAR.use>,
  title: string,
  closeLabel: string,
  onClose: () => void,
  titleId?: string,
  short?: string,
) {
  if (!topBar) return null;
  return (
    <topBar.PanelHeader
      title={title}
      titleId={titleId}
      short={short}
      closeLabel={closeLabel}
      onClose={onClose}
    />
  );
}

const SourceView = lazy(() => import("./SourceView"));

// Where the panel fits beside the page; on a phone it would cover it.
const startingPanel = () =>
  currentPreferences().listView && globalThis.matchMedia?.(WIDE).matches !== false ? "overview" : null;

// The writing modes as attributes of the workspace: the CSS does the rest (panels.css).
const modeAttributes = (chosen: Preferences) => ({
  "data-spotlight": chosen.spotlight || undefined,
  "data-top-toolbar": chosen.topToolbar || undefined,
  "data-distraction-free": chosen.distractionFree || undefined,
});

// The Markdown and JSON views, in place of the page (its chunk comes when one is chosen).
function Source(props: { editor: Editor | null; registry: BlockRegistry; view: View; onBack: () => void }) {
  const { editor, view } = props;
  if (!editor || view === "visual") return null;
  return (
    <Suspense fallback={null}>
      <SourceView editor={editor} registry={props.registry} view={view} onBack={props.onBack} />
    </Suspense>
  );
}

// The host's section with the tab on show, as the inspector takes it.
const sideOf = (entry: BlockEditorProps["entry"], side: Side, onSide: (side: Side) => void) =>
  entry && { panel: entry.panel, issues: entry.issues ?? 0, side, onSide };

const WIDE = "(min-width: 48rem)";
const INSPECTOR_KEY = "rubrel.editor.inspector";

// Where the inspector fits beside the page, it opens as editors last left it (open by default); on
// small screens, where it covers the page, it starts closed. Storage may be refused (private mode,
// quota): the default applies then.
function inspectorStartsOpen(): boolean {
  if (globalThis.matchMedia?.(WIDE).matches === false) return false;
  try {
    return localStorage.getItem(INSPECTOR_KEY) !== "closed";
  } catch {
    return true;
  }
}

function rememberInspector(open: boolean) {
  try {
    localStorage.setItem(INSPECTOR_KEY, open ? "open" : "closed");
  } catch {
    // Not remembered: the next visit opens with the default.
  }
}

// The attributes of the page's editable element. A theme paints the page its own paper (ADR 0047),
// whatever the admin's theme: what the editor draws in the page then keeps to the light tokens.
const pageAttributes = (label: string, themed: boolean): Record<string, string> => ({
  role: "textbox",
  "aria-multiline": "true",
  "aria-label": label,
  class: "rubrel-editor rubrel-content min-h-48 p-4 focus:outline-none",
  ...(themed ? { "data-theme": "light" } : {}),
});

// Text that may only be read offers nothing that would change it.
const panelsFor = (readOnly?: boolean) => (readOnly ? [] : PANELS);

type ToolsProps = Parameters<typeof BlockToolbar>[0] & { onBrowseAll: () => void };

// What changes the page from within it: the block and text toolbars and the + under the last block.
function EditingTools({ editor, registry, actions, onBrowseAll }: ToolsProps) {
  return (
    <>
      <Appender editor={editor} registry={registry} onBrowseAll={onBrowseAll} />
      <BlockToolbar editor={editor} registry={registry} actions={actions} />
      <FormatToolbar editor={editor} registry={registry} />
    </>
  );
}

// The only component that mounts Tiptap. Loaded lazily (see lazy.tsx) to keep the admin entry small.
// Layout, like Gutenberg: the editor takes the whole screen its host gives it (a box with a height):
// top bar; then the open side panel, the canvas with the page, and the inspector, each scrolling on
// its own.
export default function BlockEditor({
  value,
  onChange,
  label,
  registry,
  title,
  back,
  loadStyles,
  loadTheme,
  canManageStyles,
  canLock,
  preview,
  header,
  entry,
  actions: hostActions,
  onContentError,
  readOnly,
  media,
}: BlockEditorProps) {
  const store = useMemo(() => createMenuStore(), []);
  const actions = useMemo(() => createBlockActions(ACTIONS), []);
  const preferences = usePreferences();
  // The list view stays open where editors asked for it (K9, G10).
  const [open, setOpen] = useState<string | null>(startingPanel);
  const [view, setView] = useState<View>("visual");
  const panelId = useId();
  const [help, setHelp] = useState(false); // Lot A
  // On small screens the inspector opens over the canvas (editor.css).
  const [settings, setSettings] = useState(inspectorStartsOpen);
  const inspectorId = useId();
  // The theme's styles, once loaded: the canvas reads them from this holder (its decorations), the
  // inspector from the state.
  // A plain holder, not a ref: the extensions are built while rendering.
  const [styleSource] = useState<StyleSource>(createStyleSource);
  // Holds the theme's components for the node views of its blocks (theme-views.ts).
  const [themeViews] = useState(createThemeViews);
  // The breakpoint the canvas shows: its width and the styles resolved for it.
  const [breakpoint, setBreakpointState] = useState("base");
  const pageRef = useRef<HTMLDivElement>(null);
  const extensions = useMemo(
    () => [
      ...editingExtensions(registry, themeViews),
      mediaExtension(registry, media),
      slashMenu(registry, store),
      moveBlockExtension(registry),
      currentBlockExtension(registry),
      containerSelectExtension(registry),
      blockActionsExtension(actions, registry),
      blockRangeExtension(registry),
      appenderExtension(registry),
      keyboardParityExtension(registry),
      blockClipboardExtension(registry),
      blockDragExtension,
      ...blockSelectExtensions(registry),
      canvasStylesExtension(registry, styleSource),
      Formatting.configure({ registry }),
      shortcutsHelpExtension(() => setHelp(true)), // Lot A
      lockedBlocks(blockTypes(registry), canLock === true),
      ...lockedWhen(readOnly),
    ],
    [registry, store, actions, styleSource, themeViews, readOnly, media, canLock],
  );
  const editor = useEditor(
    {
      extensions,
      content: value as JSONContent,
      editable: !readOnly,
      immediatelyRender: false,
      editorProps: {
        attributes: pageAttributes(label, loadTheme !== undefined),
      },
      onUpdate: ({ editor: current }) => onChange(current.getJSON() as BlockDocument),
    },
    [extensions],
  );

  const [menuRequest, setMenuRequest] = useBlockContextMenu(editor);
  const topBar = TOP_BAR.use() ?? use(topBarLoading);
  const inspector = INSPECTOR.use();

  // The controls that show after a selection, and Markdown for copy and paste, load while editors
  // read the page.
  useEffect(() => (editor ? preloadWhenIdle(ICONS, CONTROLS, MARKDOWN) : undefined), [editor]);

  // Content the schema refuses is dropped by the editor without a word: tell the host instead. Only
  // what the editor opened with is checked: later values come from the editor itself.
  const [opened] = useState(value);
  const contentError = useEffectEvent(() => onContentError?.());
  useEffect(() => {
    if (!editor) return;
    try {
      editor.schema.nodeFromJSON(opened).check();
    } catch {
      contentError();
    }
  }, [editor, opened]);

  useThemeCanvas(themeViews, registry, loadTheme);
  const styles = useThemeStyles(editor, loadStyles, styleSource, breakpoint, pageRef, canManageStyles);

  const toggleSettings = () => {
    setSettings(!settings);
    rememberInspector(!settings);
  };
  const closeSettings = () => {
    toggleSettings();
    editor?.commands.focus();
  };
  const { side, chooseSide, openEntry } = useSide(editor, !!entry, settings, (open) => {
    setSettings(open);
    rememberInspector(open);
  });
  const toggle = (id: string) => setOpen((current) => (current === id ? null : id));
  const close = () => {
    setOpen(null);
    editor?.commands.focus();
  };
  const onKeyDown = (event: KeyboardEvent) => {
    const step = regionStep(event);
    if (editor && step) {
      event.preventDefault();
      // The page takes the focus at once: the command's own focus waits for a frame and could land after the next key.
      goToRegion(event.currentTarget as HTMLElement, step, () => editor.view.focus());
      return;
    }
    const panel = PANELS.find((p) => actionShortcuts(p).some((key) => matchesShortcut(event, key)));
    if (panel) {
      event.preventDefault();
      toggle(panel.id);
    }
    if (matchesShortcut(event, ENTRY_SHORTCUT)) {
      event.preventDefault();
      openEntry(false);
    }
    if (matchesShortcut(event, SETTINGS_SHORTCUT)) {
      event.preventDefault();
      toggleSettings();
    }
    // Undo and redo work from the whole screen (the inspector, the panels), not only from the text,
    // which has its own. The inspector's fields edit the document, so its undo applies there; other
    // fields (the link address, the inserter search) keep their own, and a modal dialog blocks it.
    const target = event.target as HTMLElement;
    const history = HISTORY.find(([shortcut]) => matchesShortcut(event, shortcut));
    const field =
      (target.matches("input, textarea") && !target.closest(".rubrel-inspector")) ||
      !!target.closest("dialog");
    if (editor && history && !field && !editor.view.dom.contains(target)) {
      event.preventDefault();
      history[1](editor);
    }
  };
  const panel = PANELS.find((p) => p.id === open);

  return (
    <div className="rubrel-workspace" onKeyDown={onKeyDown} {...modeAttributes(preferences)}>
      {editor && topBar ? (
        <topBar.default
          editor={editor}
          registry={registry}
          panels={panelsFor(readOnly)}
          open={open}
          panelId={panelId}
          onToggle={toggle}
          settings={settings}
          settingsId={inspectorId}
          settingsShortcut={SETTINGS_SHORTCUT}
          onToggleSettings={toggleSettings}
          onHelp={() => setHelp(true)}
          view={view}
          onView={setView}
          title={title}
          back={back}
          actions={hostActions}
        />
      ) : (
        // Holds the bar's place should its chunk fail to load (it normally comes with the editor).
        <div className="rubrel-top-bar" />
      )}
      <div className="rubrel-workspace-body">
        {editor && panel && (
          <SidePanel
            id={panelId}
            panel={panel}
            editor={editor}
            registry={registry}
            actions={actions}
            theme={() => themeViews.theme}
            preview={preview}
            styles={styles}
            breakpoint={breakpoint}
            onBreakpoint={setBreakpointState}
            close={close}
            openBlockMenu={setMenuRequest}
            header={panelHeader(topBar, t(panel.label), t(panel.closeLabel), close)}
          />
        )}
        {/* The canvas scrolls; the page in it keeps one width whatever panel is open. */}
        <div
          className="rubrel-canvas"
          role="region"
          // A theme's paper is light in both schemes (ADR 0047): all that is drawn on it keeps to the light tokens.
          data-theme={loadTheme && "light"}
          {...regionAttributes("region.canvas", "page")}
        >
          <div className="rubrel-page" ref={pageRef} data-breakpoint={breakpoint} hidden={view !== "visual"}>
            {header}
            <EditorContent editor={editor} className="rubrel-editor-frame" />
            {editor && !readOnly && (
              <EditingTools
                editor={editor}
                registry={registry}
                actions={actions}
                onBrowseAll={() => setOpen("inserter")}
              />
            )}
          </div>
          <Source editor={editor} registry={registry} view={view} onBack={() => setView("visual")} />
        </div>
        {editor &&
          settings &&
          (inspector ? (
            <inspector.Inspector
              id={inspectorId}
              editor={editor}
              registry={registry}
              styles={styles}
              breakpoint={breakpoint}
              onBreakpoint={setBreakpointState}
              entry={sideOf(entry, side, chooseSide)}
              header={(title, titleId, short) =>
                panelHeader(topBar, title, t("editor.inspector.close"), closeSettings, titleId, short)
              }
            />
          ) : (
            <aside id={inspectorId} aria-labelledby="rubrel-inspector-title" className="rubrel-inspector">
              {panelHeader(
                topBar,
                t("editor.inspector.title"),
                t("editor.inspector.close"),
                closeSettings,
                "rubrel-inspector-title",
              )}
            </aside>
          ))}
      </div>
      {/* The footer: the block path under the canvas, as Gutenberg's. */}
      {editor && <BlockPath editor={editor} registry={registry} />}
      {editor && (
        <BlockContextMenu
          editor={editor}
          registry={registry}
          actions={actions}
          request={menuRequest}
          onClose={() => setMenuRequest(null)}
        />
      )}
      <StatusLine editor={editor} />
      <ShortcutsHelp open={help} actions={actions} onClose={() => setHelp(false)} />
      <SlashMenu store={store} editorElement={editor ? (editor.view.dom as HTMLElement) : null} />
    </div>
  );
}
