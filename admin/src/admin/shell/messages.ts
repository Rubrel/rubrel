import { format, type Values } from "../../i18n";

// The words of the command palette and of the help panel, a catalog of their own: none of it is in the
// shell's chunk. The help texts themselves are served (ADR 0079). English by default (ADR 0036).
export const en = {
  "tools.search": "Search",
  "tools.help": "Help",
  "palette.label": "Command palette",
  "palette.input": "Search content, screens and actions",
  "palette.close": "Close",
  "palette.empty": "Nothing matches.",
  "palette.searching": "Searching…",
  "palette.failed": "Some results could not be loaded.",
  "palette.found": "Results: {count}",
  "palette.go": "Go to",
  "palette.actions": "Actions",
  "palette.content": "Content",
  "palette.open": "Open {name}",
  "palette.newEntry": "New entry in {name}",
  "palette.fields": "Edit the fields of {name}",
  "palette.fieldSets": "Field sets",
  "palette.upload": "Upload media",
  "palette.shortcuts": "Keyboard shortcuts and help",
  "palette.file": "Media file",
  "palette.thisEntry": "This entry",
  "palette.working": "Working…",
  "palette.done": "Done: {title}.",
  "palette.unsaved": "Nothing was done: save your changes first.",
  "palette.confirm": "{title}: are you sure?",
  "palette.confirmYes": "Confirm",
  "palette.cancel": "Cancel",
  "help.title": "Help",
  "help.close": "Close",
  "help.screen": "About this screen",
  "help.shortcuts": "Keyboard shortcuts",
  "help.anywhere": "Anywhere in the admin",
  "help.palette": "Search and commands (inside text, adds a link)",
  "help.help": "This help (inside the editor's text, the editor's shortcuts)",
  "help.results": "In the command palette",
  "help.results.move": "Move between results",
  "help.results.run": "Open the result",
  "help.results.close": "Close",
  "help.collection": "About this collection",
  "help.tour": "Take the guided tour again",
  "help.unavailable": "The help of this screen could not be loaded.",
};

export type ShellKey = keyof typeof en;

export const s = (key: ShellKey, values?: Values) => format(en[key], values);
