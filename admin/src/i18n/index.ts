import { en, type Catalog, type MessageKey } from "./en";

let active: Catalog = en;

// Placeholders use {name}; a missing value is left visible so it gets noticed in review.
export function t(key: MessageKey, values?: Record<string, string | number>): string {
  const message = active[key];
  if (!values) {
    return message;
  }
  return message.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in values ? String(values[name]) : match,
  );
}

export function setCatalog(catalog: Catalog): void {
  active = catalog;
}

export type { MessageKey, Catalog };
