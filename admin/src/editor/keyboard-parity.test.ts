import { getSchema } from "@tiptap/core";
import { EditorState, NodeSelection, TextSelection } from "@tiptap/pm/state";
import { describe, expect, it } from "vitest";
import { actionShortcuts, matchesShortcut } from "./block-actions";
import { EDIT_BLOCK_ACTIONS } from "./block-edit";
import { GROUP_BLOCK_ACTIONS } from "./block-group";
import { RANGE_BLOCK_ACTIONS } from "./block-range";
import { CORE_BLOCK_ACTIONS } from "./block-actions";
import { TRANSFORM_BLOCK_ACTIONS } from "./block-transform";
import { COLLAPSE_OTHERS, ENTRY_SHORTCUT, SETTINGS_SHORTCUT } from "./editor-chords";
import { coreExtensions } from "./extensions";
import { SELECT_ALL, selectBlockText, TEXT_CHORDS } from "./keyboard-parity";
import { PANELS } from "./panels";
import { createBlockRegistry } from "./registry";
import { HELP_SHORTCUTS } from "./shortcuts-help";

// Spec: ADR-0037, K1 of docs/specs/Editor-Gutenberg-parity.md (G17–G19, G22–G24, G27): Gutenberg's
// chords, matched exactly on both platforms, without taking another feature's chord.
const schema = getSchema(coreExtensions(createBlockRegistry()));

type Flag = "metaKey" | "ctrlKey" | "altKey" | "shiftKey";

const codeOf = (name: string) =>
  /^[a-z]$/i.test(name)
    ? `Key${name.toUpperCase()}`
    : /^\d$/.test(name)
      ? `Digit${name}`
      : name === ","
        ? "Comma"
        : name;

const flagOf = (part: string, apple: boolean): Flag =>
  part === "Mod"
    ? apple
      ? "metaKey"
      : "ctrlKey"
    : part === "Ctrl"
      ? "ctrlKey"
      : (`${part.toLowerCase()}Key` as Flag);

// The character a key types with these modifiers: Option types another one on macOS, Shift turns
// "," into "<" and digits into symbols (US layout).
function typed(name: string, event: Record<Flag, boolean>, apple: boolean) {
  if (event.altKey && apple && name.length === 1) return "†";
  if (event.shiftKey && name === ",") return "<";
  if (event.shiftKey && /^\d$/.test(name) && !event.altKey) return "!";
  return name;
}

// The event a chord produces; with Option, macOS types another character, so only the key's code
// (and keyCode) name it.
function press(shortcut: string, platform: string, extra?: Flag) {
  const parts = shortcut.split("-");
  const name = parts.pop() ?? "";
  const apple = /Mac/.test(platform);
  const code = codeOf(name);
  const event = {
    key: name,
    code,
    keyCode: code === name ? 0 : name.toUpperCase().charCodeAt(0),
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
  };
  for (const part of parts) event[flagOf(part, apple)] = true;
  if (extra) event[extra] = true;
  event.key = typed(name, event, apple);
  return event;
}

const ACTIONS = [
  ...CORE_BLOCK_ACTIONS,
  ...RANGE_BLOCK_ACTIONS,
  ...EDIT_BLOCK_ACTIONS,
  ...GROUP_BLOCK_ACTIONS,
  ...TRANSFORM_BLOCK_ACTIONS,
];

describe.each(["MacIntel", "Linux x86_64"])("K1 chords on %s", (platform) => {
  const all = [
    ...ACTIONS.flatMap((action) => actionShortcuts(action, platform).map((key) => [action.id, key] as const)),
    ...TEXT_CHORDS.flatMap((chord) =>
      chord.keys.flatMap((key) =>
        actionShortcuts({ shortcut: key }, platform).map((k) => [chord.label, k] as const),
      ),
    ),
    ...PANELS.flatMap((panel) => actionShortcuts(panel, platform).map((key) => [panel.id, key] as const)),
    ...HELP_SHORTCUTS.map((key) => ["help", key] as const),
    ["settings", SETTINGS_SHORTCUT] as const,
    ["entry", ENTRY_SHORTCUT] as const,
    ["selectAll", SELECT_ALL] as const,
    ["collapse", COLLAPSE_OTHERS] as const,
  ];
  const owners = (event: ReturnType<typeof press>) => [
    ...new Set(all.filter(([, key]) => matchesShortcut(event, key, platform)).map(([owner]) => owner)),
  ];

  it.each(all)("%s owns %s alone", (owner, key) => {
    expect(owners(press(key, platform))).toEqual([owner]);
  });

  it.each(all)("%s does not run on %s with Shift or Ctrl added", (_owner, key) => {
    for (const extra of ["shiftKey", "ctrlKey"] as const) {
      const event = press(key, platform);
      if (event[extra]) continue;
      expect(owners(press(key, platform, extra))).not.toContain(_owner);
    }
  });
});

describe("K1 chords", () => {
  it("are Gutenberg's on macOS and elsewhere", () => {
    const keys = (label: string, platform: string) =>
      TEXT_CHORDS.filter((chord) => chord.label === label).flatMap((chord) =>
        chord.keys.flatMap((key) => actionShortcuts({ shortcut: key }, platform)),
      );
    expect(keys("editor.transform.heading2", "MacIntel")).toEqual(["Ctrl-Alt-2"]);
    expect(keys("editor.transform.heading6", "Win32")).toEqual(["Shift-Alt-6"]);
    expect(keys("editor.block.paragraph", "MacIntel")).toEqual(["Ctrl-Alt-0"]);
    expect(keys("editor.shortcuts.code", "MacIntel")).toEqual(["Ctrl-Alt-x"]);
    expect(keys("editor.link.remove", "Win32")).toEqual(["Mod-Shift-k"]);
    expect(GROUP_BLOCK_ACTIONS.find((action) => action.id === "block.group")?.shortcut).toBe("Mod-g");
  });

  it("matches Mod-Shift-, by the comma key, whatever Shift types", () => {
    const event = { ...press("Mod-Shift-,", "MacIntel") };
    expect(event.key).toBe("<");
    expect(matchesShortcut(event, SETTINGS_SHORTCUT, "MacIntel")).toBe(true);
    expect(matchesShortcut({ ...event, shiftKey: false, key: "," }, SETTINGS_SHORTCUT, "MacIntel")).toBe(
      false,
    );
  });
});

describe("select all by steps", () => {
  const doc = schema.nodeFromJSON({
    type: "doc",
    content: [
      { type: "paragraph", content: [{ type: "text", text: "First block" }] },
      { type: "paragraph", content: [{ type: "text", text: "Second" }] },
      { type: "paragraph" },
    ],
  });
  const at = (from: number, to = from) =>
    EditorState.create({ doc, selection: TextSelection.create(doc, from, to) });

  it("selects the text of the block first", () => {
    const tr = selectBlockText(at(3));
    expect(tr?.selection.from).toBe(1);
    expect(tr?.selection.to).toBe(12);
  });

  it("lets select all through once the block's text is selected, in an empty block, or across blocks", () => {
    expect(selectBlockText(at(1, 12))).toBeNull();
    expect(selectBlockText(at(22))).toBeNull();
    expect(selectBlockText(at(3, 16))).toBeNull();
    expect(selectBlockText(EditorState.create({ doc, selection: NodeSelection.create(doc, 0) }))).toBeNull();
  });
});
