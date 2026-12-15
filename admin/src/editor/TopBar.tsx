import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import {
  ArrowLeft,
  EllipsisVertical,
  ListTree,
  MonitorSmartphone,
  PanelRight,
  Plus,
  Redo2,
  TextSearch,
  Undo2,
  X,
  type LucideIcon,
} from "lucide-react";
import { lazy, Suspense, useId, useRef, useState, type ReactNode, type Ref } from "react";
import { PALETTE_SHORTCUT, t } from "../i18n";
import { ariaShortcut, formatShortcut } from "./block-actions";
import type { PanelDefinition } from "./panels";
import type { BlockRegistry } from "./registry";
import type { BlockEditorProps } from "./types";
import { MODES } from "./modes-module";
import type { View } from "./ModeItems";
import { usePreferences } from "./preferences";

// Spec: ADR-0037. K2 of the parity review: the top bar laid out as Gutenberg's. Left: back to the list (when the
// host gives one), the inserter (primary), undo, redo, the document overview. Centre: the entry's
// title. Right: the device preview, the settings sidebar toggle and the options menu. Only what works
// today is shown: no save or publish until there is storage behind them (ADR 0037, #20).
// A chunk of its own, fetched with the editor's (lazy.tsx), so the editor chunk keeps its budget.

const PANEL_ICONS: Record<string, LucideIcon> = {
  inserter: Plus,
  overview: ListTree,
  preview: MonitorSmartphone,
};

// Lucide at the design system's size and stroke (ADR 0028: 20 px, 1.5).
const icon = (Icon: LucideIcon) => <Icon aria-hidden="true" size={20} strokeWidth={1.5} />;

type Tip = "start" | "center" | "end";

// The tooltip: the label and the chord, on hover (after a short delay) and at once on keyboard
// focus; Escape hides it (WCAG 1.4.13). Hidden from assistive technologies, which read the button's
// name and aria-keyshortcuts instead.
function WithTip(props: { label: string; shortcut?: string; align: Tip; children: ReactNode }) {
  const [dismissed, setDismissed] = useState(false);
  return (
    <span
      className="rubrel-tip-host"
      data-dismissed={dismissed || undefined}
      onKeyDown={(event) => event.key === "Escape" && setDismissed(true)}
      onPointerLeave={() => setDismissed(false)}
      onBlur={() => setDismissed(false)}
    >
      {props.children}
      <span className="rubrel-tip" data-align={props.align} aria-hidden="true">
        <span className="rubrel-tip-box">
          {props.label}
          {props.shortcut && <kbd>{formatShortcut(props.shortcut)}</kbd>}
        </span>
      </span>
    </span>
  );
}

type BarButtonProps = {
  label: string;
  icon: LucideIcon;
  shortcut?: string;
  primary?: boolean;
  pressed?: boolean;
  expanded?: boolean;
  controls?: string;
  // Stays focusable and named, as Gutenberg's undo: aria-disabled rather than disabled.
  disabled?: boolean;
  popup?: boolean;
  align?: Tip;
  ref?: Ref<HTMLButtonElement>;
  onClick: () => void;
};

function BarButton({ ref, ...props }: BarButtonProps) {
  // The names beside the icons, where editors asked for them (K9, G7).
  const labels = usePreferences().labels;
  return (
    <WithTip label={props.label} shortcut={props.shortcut} align={props.align ?? "center"}>
      <button
        ref={ref}
        type="button"
        className={props.primary ? "rubrel-bar-button rubrel-bar-button-primary" : "rubrel-bar-button"}
        aria-label={props.label}
        aria-pressed={props.pressed}
        aria-expanded={props.expanded}
        aria-haspopup={props.popup ? "menu" : undefined}
        aria-controls={props.controls}
        aria-disabled={props.disabled || undefined}
        aria-keyshortcuts={props.shortcut ? ariaShortcut(props.shortcut) : undefined}
        // Keep the editor's selection: undo and panels act on it.
        onMouseDown={(event) => event.preventDefault()}
        onClick={() => !props.disabled && props.onClick()}
      >
        {icon(props.icon)}
        {labels && <span className="rubrel-bar-text">{props.label}</span>}
      </button>
    </WithTip>
  );
}

// The header of a side panel or of the settings sidebar (K11): its title and a close button, sticky
// at the top of the panel. It lives here, with the Lucide icons, to keep them out of the editor chunk.
export function PanelHeader(props: {
  title: string;
  // What shows instead of the title, which stays the heading's name (the block card below says
  // which block the settings are of).
  short?: string;
  titleId?: string;
  closeLabel: string;
  onClose: () => void;
}) {
  return (
    <div className="rubrel-panel-header">
      <h2 id={props.titleId} className="rubrel-panel-title">
        {props.short ? (
          <>
            <span className="sr-only">{props.title}</span>
            <span aria-hidden="true">{props.short}</span>
          </>
        ) : (
          props.title
        )}
      </h2>
      <BarButton label={props.closeLabel} icon={X} align="end" onClick={props.onClose} />
    </div>
  );
}

const OptionsMenu = lazy(() => import("./EditorOptionsMenu"));

const PreferencesDialog = lazy(() => import("./PreferencesDialog"));

function Options(props: {
  editor: Editor;
  registry: BlockRegistry;
  onHelp: () => void;
  view: View;
  onView: (view: View) => void;
}) {
  const [open, setOpen] = useState(false);
  const [preferences, setPreferences] = useState(false);
  // The modes are there by the time the menu opens.
  const modes = MODES.use();
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  const close = (focusButton: boolean) => {
    setOpen(false);
    if (focusButton) button.current?.focus();
  };
  return (
    <span className="relative">
      <BarButton
        ref={button}
        label={t("editor.topBar.options")}
        icon={EllipsisVertical}
        popup
        expanded={open}
        controls={open ? id : undefined}
        align="end"
        onClick={() => (open ? close(true) : setOpen(true))}
      />
      {open && modes && (
        <Suspense fallback={null}>
          <OptionsMenu
            {...props}
            id={id}
            button={button}
            close={close}
            onPreferences={() => setPreferences(true)}
          />
        </Suspense>
      )}
      {preferences && (
        <Suspense fallback={null}>
          <PreferencesDialog registry={props.registry} onClose={() => setPreferences(false)} />
        </Suspense>
      )}
    </span>
  );
}

export type TopBarProps = {
  editor: Editor;
  registry: BlockRegistry;
  panels: readonly PanelDefinition[];
  open: string | null;
  panelId: string;
  onToggle: (id: string) => void;
  settings: boolean;
  settingsId: string;
  settingsShortcut: string;
  onToggleSettings: () => void;
  onHelp: () => void;
  view: View;
  onView: (view: View) => void;
} & Pick<BlockEditorProps, "title" | "back" | "actions">;

export default function TopBar(props: TopBarProps) {
  const { editor, panels, open } = props;
  const history = useEditorState({
    editor,
    selector: ({ editor: current }) => ({ undo: current.can().undo(), redo: current.can().redo() }),
    equalityFn: (a, b) => b !== null && a.undo === b.undo && a.redo === b.redo,
  });
  const panel = (id: string, primary = false) => {
    const definition = panels.find((candidate) => candidate.id === id);
    if (!definition) return null;
    const expanded = open === id;
    return (
      <BarButton
        label={t(definition.label)}
        icon={primary && expanded ? X : (PANEL_ICONS[id] ?? Plus)}
        shortcut={definition.shortcut}
        primary={primary}
        pressed={expanded}
        controls={expanded ? props.panelId : undefined}
        align={primary && !props.back ? "start" : "center"}
        onClick={() => props.onToggle(id)}
      />
    );
  };
  return (
    <div role="toolbar" aria-label={t("editor.topBar.label")} data-region="" className="rubrel-top-bar">
      <div className="rubrel-top-bar-group">
        {props.back && (
          <WithTip label={props.back.label} align="start">
            <a href={props.back.href} className="rubrel-bar-button" aria-label={props.back.label}>
              {icon(ArrowLeft)}
            </a>
          </WithTip>
        )}
        {panel("inserter", true)}
        <BarButton
          label={t("editor.topBar.undo")}
          icon={Undo2}
          shortcut="Mod-z"
          disabled={!history.undo}
          onClick={() => editor.chain().focus().undo().run()}
        />
        <BarButton
          label={t("editor.topBar.redo")}
          icon={Redo2}
          shortcut="Mod-Shift-z"
          disabled={!history.redo}
          onClick={() => editor.chain().focus().redo().run()}
        />
        {panel("overview")}
      </div>
      {props.title ? (
        <h2 className="rubrel-top-bar-title" title={props.title}>
          {props.title}
        </h2>
      ) : (
        <span />
      )}
      <div className="rubrel-top-bar-group rubrel-top-bar-end">
        {props.actions}
        {/* The admin's command palette, which its shell holds (F-RECH-01): admin screens only. */}
        {props.back && (
          <BarButton
            label={t("editor.topBar.search")}
            icon={TextSearch}
            shortcut={PALETTE_SHORTCUT}
            onClick={() => window.dispatchEvent(new Event("rubrel:palette"))}
          />
        )}
        {panel("preview")}
        <BarButton
          label={t("editor.topBar.settings")}
          icon={PanelRight}
          shortcut={props.settingsShortcut}
          pressed={props.settings}
          controls={props.settings ? props.settingsId : undefined}
          onClick={props.onToggleSettings}
        />
        <Options
          editor={editor}
          registry={props.registry}
          onHelp={props.onHelp}
          view={props.view}
          onView={props.onView}
        />
      </div>
    </div>
  );
}
