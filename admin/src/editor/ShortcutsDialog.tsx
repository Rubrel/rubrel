import { useEffect, useId, useRef, type KeyboardEvent } from "react";
import { t, type MessageKey } from "../i18n";
import { actionLabel, actionShortcuts, formatShortcut, type BlockActions } from "./block-actions";
import { PANELS } from "./panels";
import { COLLAPSE_OTHERS, SETTINGS_SHORTCUT } from "./editor-chords";
import { SELECT_ALL, TEXT_CHORDS } from "./keyboard-parity";
import { HELP_SHORTCUTS } from "./shortcuts-help";

// Lot A: the keyboard shortcuts help (lazy chunk). Block actions and panels come from their
// registries, so a new action appears here by itself. Text shortcuts are those of Tiptap's
// StarterKit, which has no registry to read them from.
type Row = { label: string; keys: string[] };

const text = (rows: [MessageKey, ...string[]][]): Row[] =>
  rows.map(([label, ...keys]) => ({ label: t(label), keys }));

// StarterKit's chords, then Gutenberg's for the same command (keyboard-parity.ts), on one row.
const withChords = (label: MessageKey, ...keys: string[]): [MessageKey, ...string[]] => [
  label,
  ...keys,
  ...TEXT_CHORDS.filter((chord) => chord.label === label).flatMap((chord) =>
    chord.keys.flatMap((key) => actionShortcuts({ shortcut: key })),
  ),
];

const FORMATTING = text([
  ["editor.shortcuts.bold", "Mod-b"],
  ["editor.shortcuts.italic", "Mod-i"],
  ["editor.shortcuts.underline", "Mod-u"],
  ["editor.shortcuts.strike", "Mod-Shift-s"],
  withChords("editor.shortcuts.code", "Mod-e"),
  withChords("editor.link.remove"),
  withChords("editor.block.paragraph", "Mod-Alt-0"),
  withChords("editor.transform.heading1", "Mod-Alt-1"),
  withChords("editor.transform.heading2", "Mod-Alt-2"),
  withChords("editor.transform.heading3", "Mod-Alt-3"),
  withChords("editor.transform.heading4", "Mod-Alt-4"),
  withChords("editor.transform.heading5", "Mod-Alt-5"),
  withChords("editor.transform.heading6", "Mod-Alt-6"),
  ["editor.block.bulletList", "Mod-Shift-8"],
  ["editor.block.orderedList", "Mod-Shift-7"],
  ["editor.block.blockquote", "Mod-Shift-b"],
  ["editor.block.codeBlock", "Mod-Alt-c"],
]);

// Typed at the start of a line (blocks) or around words (marks); shown as typed.
const MARKDOWN: [MessageKey, string][] = [
  ["editor.transform.heading1", "# "],
  ["editor.transform.heading2", "## "],
  ["editor.transform.heading3", "### "],
  ["editor.block.bulletList", "- "],
  ["editor.block.orderedList", "1. "],
  ["editor.block.blockquote", "> "],
  ["editor.block.codeBlock", "```"],
  ["editor.block.horizontalRule", "---"],
  ["editor.shortcuts.bold", "**text**"],
  ["editor.shortcuts.italic", "*text*"],
  ["editor.shortcuts.code", "`text`"],
  ["editor.shortcuts.strike", "~~text~~"],
];

function sections(actions: BlockActions): { title: MessageKey; rows: Row[] }[] {
  const editor: Row[] = [
    { label: t("editor.shortcuts.title"), keys: HELP_SHORTCUTS },
    { label: t("editor.shortcuts.rail"), keys: ["Alt-F10"] },
    { label: t("editor.topBar.undo"), keys: ["Mod-z"] },
    { label: t("editor.topBar.redo"), keys: ["Mod-Shift-z"] },
    { label: t("editor.shortcuts.selectAll"), keys: [SELECT_ALL] },
    { label: t("editor.topBar.settings"), keys: [SETTINGS_SHORTCUT] },
    ...PANELS.filter((panel) => panel.shortcut).map((panel) => ({
      label: t(panel.label),
      keys: actionShortcuts(panel),
    })),
    { label: t("editor.shortcuts.collapseOthers"), keys: [COLLAPSE_OTHERS] },
  ];
  const blocks = actions
    .list()
    .filter((action) => action.shortcut ?? action.hint)
    .map((action) => ({
      label: actionLabel(action, null),
      keys: action.shortcut ? actionShortcuts(action) : [action.hint ?? ""],
    }));
  return [
    { title: "editor.shortcuts.global", rows: editor },
    { title: "editor.shortcuts.blocks", rows: blocks },
    { title: "editor.shortcuts.text", rows: FORMATTING },
  ];
}

const kbdClass = "rounded-sm border border-border bg-muted px-1.5 py-0.5 font-mono text-xs";

export default function ShortcutsDialog({
  actions,
  onClose,
}: {
  actions: BlockActions;
  onClose: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  // Modal: the rest of the page is inert; closing gives the focus back to where it was.
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null;
    dialog.current?.showModal();
    return () => previous?.focus();
  }, []);

  // Tab and Shift+Tab cycle inside the dialog instead of leaving for the browser's own controls.
  const trapTab = (event: KeyboardEvent<HTMLDialogElement>) => {
    if (event.key !== "Tab") return;
    const stops = [...event.currentTarget.querySelectorAll<HTMLElement>("button, [tabindex='0']")];
    const edge = event.shiftKey ? stops[0] : stops[stops.length - 1];
    if (document.activeElement === edge) {
      event.preventDefault();
      (event.shiftKey ? stops[stops.length - 1] : stops[0])?.focus();
    }
  };

  return (
    <dialog
      ref={dialog}
      aria-labelledby={titleId}
      className="m-auto max-h-[80vh] w-[min(40rem,90vw)] rounded-sm border border-border bg-card p-0 text-foreground backdrop:bg-foreground/40"
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onKeyDown={trapTab}
      onClick={(event) => event.target === event.currentTarget && onClose()}
    >
      <div className="flex items-center justify-between border-b border-border px-4 py-2">
        <h2 id={titleId} className="font-display text-heading">
          {t("editor.shortcuts.title")}
        </h2>
        <button type="button" className="rounded-sm px-2 py-1 text-sm hover:bg-accent" onClick={onClose}>
          {t("editor.shortcuts.close")}
        </button>
      </div>
      <div
        tabIndex={0}
        aria-labelledby={titleId}
        role="region"
        className="max-h-[65vh] overflow-y-auto px-4 py-3"
      >
        {sections(actions).map((section) => (
          <section key={section.title} className="mb-4">
            <h3 className="mb-1 font-medium">{t(section.title)}</h3>
            <dl className="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-sm">
              {section.rows.map((row) => (
                <div key={row.label} className="contents">
                  <dt>{row.label}</dt>
                  <dd className="flex gap-1">
                    {row.keys.map((key) => (
                      <kbd key={key} className={kbdClass}>
                        {formatShortcut(key)}
                      </kbd>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        ))}
        <section>
          <h3 className="mb-1 font-medium">{t("editor.shortcuts.markdown")}</h3>
          <dl className="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-sm">
            {MARKDOWN.map(([label, typed]) => (
              <div key={typed} className="contents">
                <dt>{t(label)}</dt>
                <dd>
                  <kbd className={kbdClass}>{typed}</kbd>
                </dd>
              </div>
            ))}
          </dl>
        </section>
      </div>
    </dialog>
  );
}
