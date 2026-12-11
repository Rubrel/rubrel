// English catalog, the default interface language (ADR 0036). Other languages are added as
// sibling catalogs with the same keys; the type below makes a missing key a compile error.
export const en = {
  "app.title": "Rubrel",
  "app.harnessNotice":
    "Harness demo page: it is used for the accessibility check until the admin screens are ready.",
  "editor.label": "Content",
  "editor.loading": "Loading the editor…",
} as const;

export type MessageKey = keyof typeof en;
export type Catalog = Record<MessageKey, string>;
