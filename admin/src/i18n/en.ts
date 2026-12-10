// English catalog, the default interface language (ADR 0036). Other languages are added as
// sibling catalogs with the same keys; the type below makes a missing key a compile error.
export const en = {
  "app.title": "Rubrel",
  "app.harnessNotice":
    "Harness demo page: it is used for the accessibility check until the admin screens are ready.",
  "editor.label": "Content",
  "editor.loading": "Loading the editor…",
  "editor.handle.up": "Move block up",
  "editor.handle.down": "Move block down",
  "editor.handle.drag": "Drag to move block",
  "editor.inspector.title": "Block settings",
  "editor.inspector.for": "{block} settings",
  "editor.inspector.empty": "Select a block to edit its settings.",
  "editor.insert.menu": "Insert a block",
  "editor.insert.empty": "No matching block",
  "editor.insert.heading2": "Heading 2",
  "editor.insert.heading3": "Heading 3",
  "editor.insert.bulletList": "Bulleted list",
  "editor.insert.orderedList": "Numbered list",
  "editor.insert.blockquote": "Quote",
  "editor.insert.codeBlock": "Code",
  "editor.insert.horizontalRule": "Divider",
} as const;

export type MessageKey = keyof typeof en;
export type Catalog = Record<MessageKey, string>;
