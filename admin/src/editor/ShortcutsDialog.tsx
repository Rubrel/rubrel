import { HELP_SHORTCUTS, PALETTE_SHORTCUT, t, type MessageKey } from "../i18n";
import { actionLabel, actionShortcuts, formatShortcut, type BlockActions } from "./block-actions";
import { Kbd } from "@/components/ui/kbd";
import { KeyList, Sheet } from "./Modal";
import { PANELS } from "./panels";
import { COLLAPSE_OTHERS, ENTRY_SHORTCUT, SETTINGS_SHORTCUT } from "./editor-chords";
import { SELECT_ALL, TEXT_CHORDS } from "./keyboard-parity";
import { words } from "./words";

const w = words({
  select: "Select or clear the block",
  regions: "Move between regions",
});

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
    { label: t("editor.shortcuts.link"), keys: [PALETTE_SHORTCUT] },
    { label: t("editor.shortcuts.palette"), keys: [PALETTE_SHORTCUT] },
    { label: t("editor.shortcuts.rail"), keys: ["Alt-F10"] },
    { label: t("editor.topBar.undo"), keys: ["Mod-z"] },
    { label: t("editor.topBar.redo"), keys: ["Mod-Shift-z"] },
    { label: t("editor.shortcuts.selectAll"), keys: [SELECT_ALL] },
    { label: t("editor.topBar.settings"), keys: [SETTINGS_SHORTCUT] },
    { label: t("editor.side.entryTitle"), keys: [ENTRY_SHORTCUT] },
    ...PANELS.filter((panel) => panel.shortcut).map((panel) => ({
      label: t(panel.label),
      keys: actionShortcuts(panel),
    })),
    { label: t("editor.shortcuts.collapseOthers"), keys: [COLLAPSE_OTHERS] },
    { label: w("select"), keys: ["Escape"] },
    { label: w("regions"), keys: ["Ctrl-`", "Ctrl-Shift-`", "Ctrl-Alt-n", "Ctrl-Alt-p"] },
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

const formatted = (rows: Row[]): Row[] =>
  rows.map((row) => ({ label: row.label, keys: row.keys.map((key) => formatShortcut(key)) }));

export default function ShortcutsDialog({
  actions,
  onClose,
}: {
  actions: BlockActions;
  onClose: () => void;
}) {
  return (
    <Sheet title={t("editor.shortcuts.title")} close={t("editor.shortcuts.close")} onClose={onClose}>
      {sections(actions).map((section) => (
        <KeyList key={section.title} title={t(section.title)} rows={formatted(section.rows)} />
      ))}
      <section>
        <h3 className="mb-1 font-medium">{t("editor.shortcuts.markdown")}</h3>
        <dl className="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-sm">
          {MARKDOWN.map(([label, typed]) => (
            <div key={typed} className="contents">
              <dt>{t(label)}</dt>
              <dd>
                <Kbd>{typed}</Kbd>
              </dd>
            </div>
          ))}
        </dl>
      </section>
    </Sheet>
  );
}
