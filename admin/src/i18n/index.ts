import { en, type Catalog, type MessageKey } from "./en";

let active: Catalog = en;
let rules = new Intl.PluralRules("en");
// The interface's texts in its language, by their English text; none in English (ADR 0103).
let texts: Record<string, string> = {};

// The language tag that dates, numbers and names of languages are written in.
export let locale = "en";

// Keys of plural messages, without their category: "editor.range.count" for "editor.range.count.other".
export type PluralKey = { [K in MessageKey]: K extends `${infer Base}.other` ? Base : never }[MessageKey];

export type Values = Record<string, string | number>;

// The message of a catalog loaded with its own chunk (the admin's screens), in the interface's language.
export function format(message: string, values?: Values): string {
  return fill(texts[message] ?? message, values);
}

// Placeholders use {name}; a missing value is left visible so it gets noticed in review.
function fill(message: string, values?: Values): string {
  if (!values) {
    return message;
  }
  return message.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in values ? String(values[name]) : match,
  );
}

export function t(key: MessageKey, values?: Values): string {
  return fill(active[key], values);
}

// A message that depends on a number: the catalog has one key per plural category of its language
// ("….one", "….other", and "….few" or "….many" where the language has them), chosen with
// Intl.PluralRules; "….other" is used when the language's category has no key. {count} is filled.
export function plural(key: PluralKey, count: number): string {
  const form = `${key}.${rules.select(count)}`;
  return t((form in active ? form : `${key}.other`) as MessageKey, { count });
}

export function setCatalog(catalog: Catalog, tag = "en", translated: Record<string, string> = {}): void {
  active = catalog;
  texts = translated;
  locale = tag;
  rules = new Intl.PluralRules(tag);
}

// A schema of the core with its titles and descriptions in the interface's language. Those of a theme
// or of the site's own model are not passed here: they are shown as their authors wrote them.
export function localizeSchema<T>(schema: T): T {
  const text = (value: string) => texts[`schema:${value}`] ?? format(value);
  const read = (key: string, value: unknown) => {
    if (key === "x-rubrel-titles") {
      return Object.fromEntries(
        Object.entries(value as object).map(([option, title]) => [option, text(title)]),
      );
    }
    return ["title", "description", "x-rubrel-group"].includes(key) && typeof value === "string"
      ? text(value)
      : value;
  };
  return JSON.parse(JSON.stringify(schema), read) as T;
}

export type { MessageKey, Catalog };

// Keyboard chords: matching and per-platform labels, shared by the editor and the admin shell. Beside the
// messages, so that the shell does not load the editor to name a key, and no chunk of its own adds a
// line to every lazy chunk's preload list.

const APPLE = /Mac|iPhone|iPad/;

// Punctuation keys read from their place on the keyboard when Shift changes the character
// (Shift+, types "<" on a US layout).
const KEY_CODES: Record<string, string> = { ",": "Comma" };

const KEY_NAMES: Record<string, string> = { ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→" };

// "Mod-Shift-d" → "⌘⇧D" on Apple devices, "Ctrl+Shift+D" elsewhere: for menus and the help dialog.
export function formatShortcut(shortcut: string, platform = globalThis.navigator?.platform ?? ""): string {
  const apple = APPLE.test(platform);
  const parts = shortcut.split("-").map((part) => {
    switch (part) {
      case "Mod":
        return apple ? "⌘" : "Ctrl";
      case "Alt":
        return apple ? "⌥" : "Alt";
      case "Shift":
        return apple ? "⇧" : "Shift";
      case "Ctrl":
        return apple ? "⌃" : "Ctrl";
      default:
        return KEY_NAMES[part] ?? (part.length === 1 ? part.toUpperCase() : part);
    }
  });
  return parts.join(apple ? "" : "+");
}

// aria-keyshortcuts value: "Mod-Shift-d" → "Meta+Shift+D" on Apple devices, "Control+Shift+D" elsewhere.
export function ariaShortcut(shortcut: string, platform = globalThis.navigator?.platform ?? ""): string {
  const mod = APPLE.test(platform) ? "Meta" : "Control";
  return shortcut
    .split("-")
    .map((part) =>
      part === "Mod" ? mod : part === "Ctrl" ? "Control" : part.length === 1 ? part.toUpperCase() : part,
    )
    .join("+");
}

function sameKey(event: Parameters<typeof matchesShortcut>[0], key: string, apple: boolean): boolean {
  // With Option, macOS types another character (Option-o gives "ø"): the key's letter in the
  // current layout (keyCode, as ProseMirror reads it) decides then, so Z stays Z on AZERTY and
  // QWERTZ. Only there: elsewhere Alt does not change the character, and AltGr's is a character.
  const letter = event.keyCode ? String.fromCharCode(event.keyCode) : event.code?.slice(3);
  return (
    event.key.toLowerCase() === key.toLowerCase() ||
    (apple && event.altKey && key.length === 1 && letter?.toLowerCase() === key.toLowerCase()) ||
    (KEY_CODES[key] !== undefined && event.code === KEY_CODES[key])
  );
}

// Whether a key event is the given shortcut, for shortcuts handled outside ProseMirror (panels).
export function matchesShortcut(
  event: Pick<KeyboardEvent, "key" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey"> & {
    code?: string;
    keyCode?: number;
  },
  shortcut: string,
  platform = globalThis.navigator?.platform ?? "",
): boolean {
  const parts = shortcut.split("-");
  const key = parts.pop() ?? "";
  const apple = APPLE.test(platform);
  // Outside Apple devices AltGr is reported as Ctrl+Alt: a character it typed (AltGr+C gives "ć" in
  // Polish) is text, never a Ctrl+Alt chord. ProseMirror's keymap makes the same exception.
  const altGr =
    !apple &&
    event.ctrlKey &&
    event.altKey &&
    event.key.length === 1 &&
    event.key.toLowerCase() !== key.toLowerCase();
  if (altGr) return false;
  const wants = new Set(parts.map((part) => (part === "Mod" ? (apple ? "Meta" : "Ctrl") : part)));
  return (
    sameKey(event, key, apple) &&
    event.metaKey === wants.has("Meta") &&
    event.ctrlKey === wants.has("Ctrl") &&
    event.altKey === wants.has("Alt") &&
    event.shiftKey === wants.has("Shift")
  );
}

// Gutenberg's help chord (Shift+Alt+H), and Mod-/ as a second key.
export const HELP_SHORTCUTS = ["Shift-Alt-h", "Mod-/"];

// The admin's command palette; inside text, the same chord adds a link (formatting.ts).
export const PALETTE_SHORTCUT = "Mod-k";
