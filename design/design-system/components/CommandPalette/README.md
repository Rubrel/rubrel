# CommandPalette

Global ⌘K command palette, based on the shadcn/ui `Command` (cmdk): search for an entry, go to a screen, run an action, or query the assistant.

- Groups in this order: Entries, Media, Actions, Settings, Assistant; headings in `overline`.
- Active item in `accent` (cinabre-soft); matches highlighted in `cinabre-soft`.
- Metadata and shortcuts on the right in `data` (IBM Plex Mono).
- The Assistant group is marked with the asterism ⁂ in `assist`; the query is sent as is to the AI, which responds with results, never with a direct action.
- `popover` background, radius `radius-lg`, shadow `shadow-overlay`, width 560 px.
- Modules add their commands through the extension API, never by modifying the palette.
