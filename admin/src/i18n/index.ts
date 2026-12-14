import { en, type Catalog, type MessageKey } from "./en";

let active: Catalog = en;
let rules = new Intl.PluralRules("en");

// Keys of plural messages, without their category: "editor.range.count" for "editor.range.count.other".
export type PluralKey = { [K in MessageKey]: K extends `${infer Base}.other` ? Base : never }[MessageKey];

export type Values = Record<string, string | number>;

// Placeholders use {name}; a missing value is left visible so it gets noticed in review. Catalogs
// loaded with their own chunk (the admin's screens) format their messages with it too.
export function format(message: string, values?: Values): string {
  if (!values) {
    return message;
  }
  return message.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in values ? String(values[name]) : match,
  );
}

export function t(key: MessageKey, values?: Values): string {
  return format(active[key], values);
}

// A message that depends on a number: the catalog has one key per plural category of its language
// ("….one", "….other", and "….few" or "….many" where the language has them), chosen with
// Intl.PluralRules; "….other" is used when the language's category has no key. {count} is filled.
export function plural(key: PluralKey, count: number): string {
  const form = `${key}.${rules.select(count)}`;
  return t((form in active ? form : `${key}.other`) as MessageKey, { count });
}

export function setCatalog(catalog: Catalog, locale = "en"): void {
  active = catalog;
  rules = new Intl.PluralRules(locale);
}

export type { MessageKey, Catalog };
