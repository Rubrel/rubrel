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

// Keyboard chords: matching and per-platform labels, shared by the editor and the admin shell. Beside the
// messages, so that the shell does not load the editor to name a key, and no chunk of its own adds a
// line to every lazy chunk's preload list.

const APPLE = /Mac|iPhone|iPad/;

// Every chord of an action on this platform, its own shortcut first, without repeats ("Access-z"
// is "Shift-Alt-z" outside Apple devices).
export function actionShortcuts(
  action: { shortcut?: string; aliases?: readonly string[] },
  platform = globalThis.navigator?.platform ?? "",
): string[] {
  const access = APPLE.test(platform) ? "Ctrl-Alt" : "Shift-Alt";
  const all = [action.shortcut, ...(action.aliases ?? [])].flatMap((shortcut) =>
    shortcut ? [shortcut.replace("Access", access)] : [],
  );
  return [...new Set(all)];
}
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
