import { Extension } from "@tiptap/core";

import { HELP_SHORTCUTS } from "../i18n";

// Lot A: the keyboard shortcuts help, as in Gutenberg.
export { HELP_SHORTCUTS };

// Opens the help from the text. ProseMirror's keymap reads the physical key when Alt changes the
// character (Option+Shift+H types "Ó" on a Mac), so the shortcut works on every layout.
export function shortcutsHelpExtension(open: () => void) {
  return Extension.create({
    name: "shortcutsHelp",
    addKeyboardShortcuts: () =>
      Object.fromEntries(
        HELP_SHORTCUTS.map((shortcut) => [
          shortcut,
          () => {
            open();
            return true;
          },
        ]),
      ),
  });
}
