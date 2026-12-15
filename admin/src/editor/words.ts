import { format, type Values } from "../i18n";

// The words of the parity batches K4 to K9 (docs/specs/Editor-Gutenberg-parity.md), in a catalog of
// the editor's own: the admin's catalog (i18n/en.ts) is in the entry chunk, which has no room left,
// while these ship with the editor chunk or with the lazy chunk that shows them. English by
// default (ADR 0036).
const en = {
  "region.top": "Editor top bar",
  "region.panel": "Side panel",
  "region.canvas": "Editor content",
  "region.settings": "Block settings",
  "region.path": "Block path",
  "region.moved": "{region} region",
  "selected.block": "{block} selected",
  "selected.cleared": "Selection cleared",
  "level.label": "Change level",
  "level.item": "Heading {level}",
  "list.indent": "Indent",
  "list.outdent": "Outdent",
  "list.ordered": "Ordered list",
  "list.unordered": "Unordered list",
  "column.add": "Add column",
  "mover.group": "Move",
  "inserter.recent": "Most used",
  "inserter.drag": "Drag onto the page, or press Enter to insert",
  "view.group": "View",
  "view.topToolbar": "Top toolbar",
  "view.spotlight": "Spotlight",
  "view.distractionFree": "Distraction free",
  "view.editor": "Editor",
  "view.visual": "Visual editor",
  "view.markdown": "Markdown",
  "view.json": "JSON",
  "view.back": "Back to the visual editor",
  "view.readOnly": "Read-only text of the page. Switch back to the visual editor to change it.",
  "preferences.title": "Preferences",
  "preferences.open": "Preferences",
  "preferences.close": "Close",
  "preferences.general": "General",
  "preferences.accessibility": "Accessibility",
  "preferences.blocks": "Blocks",
  "preferences.blockPath": "Show the block path",
  "preferences.listView": "Keep the list view open",
  "preferences.labels": "Show text on the top bar's buttons",
  "preferences.caret": "Keep the caret inside the block while using the arrow keys",
  "preferences.hidden": "Blocks the inserter lists. Clear a block to hide it.",
  "shortcuts.regionNext": "Go to the next region",
  "shortcuts.regionPrevious": "Go to the previous region",
  "shortcuts.select": "Select the block, then clear the selection",
};

export type WordKey = keyof typeof en;

export const w = (key: WordKey, values?: Values) => format(en[key], values);
