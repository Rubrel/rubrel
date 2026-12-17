// Chords of the editor's frame, shared by the editor and the shortcuts help (a lazy chunk, which
// must not import the editor itself).

// Gutenberg's chord for the settings sidebar.
export const SETTINGS_SHORTCUT = "Mod-Shift-,";

// Opens the sidebar on the entry's tab (ours: the editor's own name for it, letter of "entry").
export const ENTRY_SHORTCUT = "Shift-Alt-e";

// Gutenberg's list view chord: collapse every branch but the focused block's (ListView.tsx).
export const COLLAPSE_OTHERS = "Alt-l";

// The host asks for its section of the sidebar: the shell's command palette, a failed publish. The detail
// `{ invalid: true }` puts the focus on the first field that needs attention.
export const OPEN_ENTRY_EVENT = "rubrel:open-entry";
