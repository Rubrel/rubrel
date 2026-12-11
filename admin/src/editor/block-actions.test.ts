import { describe, expect, it } from "vitest";
import {
  actionShortcuts,
  ariaShortcut,
  CORE_BLOCK_ACTIONS,
  createBlockActions,
  formatShortcut,
  matchesShortcut,
  type BlockAction,
} from "./block-actions";
import { EDIT_BLOCK_ACTIONS } from "./block-edit";
import { GROUP_BLOCK_ACTIONS } from "./block-group";
import { RANGE_BLOCK_ACTIONS } from "./block-range";
import { TRANSFORM_BLOCK_ACTIONS } from "./block-transform";

// Spec: ADR-0037 (one list of block actions feeds the block toolbar, its menu, shortcuts and their help).
const action = (id: string, shortcut?: string): BlockAction => ({
  id,
  label: "editor.toolbar.up",
  icon: "•",
  group: "edit",
  shortcut,
  enabled: () => true,
  run: () => true,
});
const key = (
  k: string,
  mods: Partial<Record<"metaKey" | "ctrlKey" | "altKey" | "shiftKey", boolean>> = {},
) => ({
  key: k,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...mods,
});

describe("block actions", () => {
  it("keeps the core actions in order and refuses duplicates", () => {
    const actions = createBlockActions(CORE_BLOCK_ACTIONS);
    expect(actions.list().map((a) => a.id)).toEqual(["block.moveUp", "block.moveDown", "block.selectParent"]);
    expect(() => actions.register(action("block.moveUp"))).toThrow(/already registered/);
    expect(() => actions.register(action("block.other", "Alt-Shift-ArrowUp"))).toThrow(
      /taken by "block.moveUp"/,
    );
    actions.register(action("block.duplicate", "Mod-Shift-d"));
    expect(actions.get("block.duplicate")?.shortcut).toBe("Mod-Shift-d");
  });

  it("shows shortcuts the way each platform writes them", () => {
    expect(formatShortcut("Mod-Shift-d", "MacIntel")).toBe("⌘⇧D");
    expect(formatShortcut("Mod-Shift-d", "Win32")).toBe("Ctrl+Shift+D");
    expect(formatShortcut("Alt-Shift-ArrowUp", "MacIntel")).toBe("⌥⇧↑");
    expect(ariaShortcut("Mod-Alt-t", "MacIntel")).toBe("Meta+Alt+T");
    expect(ariaShortcut("Mod-Alt-t", "Linux x86_64")).toBe("Control+Alt+T");
  });

  it("matches key events against shortcuts", () => {
    expect(matchesShortcut(key("D", { metaKey: true, shiftKey: true }), "Mod-Shift-d", "MacIntel")).toBe(
      true,
    );
    expect(matchesShortcut(key("d", { ctrlKey: true, shiftKey: true }), "Mod-Shift-d", "Win32")).toBe(true);
    expect(matchesShortcut(key("d", { ctrlKey: true }), "Mod-Shift-d", "Win32")).toBe(false);
    expect(matchesShortcut(key("o", { ctrlKey: true, altKey: true }), "Mod-Alt-o", "MacIntel")).toBe(false);
  });
});

// Spec: ADR-0037, parity review C1 and C9 (chords matched exactly; Gutenberg's move and remove chords).
const ALL_ACTIONS = [
  ...CORE_BLOCK_ACTIONS,
  ...RANGE_BLOCK_ACTIONS,
  ...EDIT_BLOCK_ACTIONS,
  ...GROUP_BLOCK_ACTIONS,
  ...TRANSFORM_BLOCK_ACTIONS,
];
const MODIFIERS = { Mod: "", Ctrl: "ctrlKey", Alt: "altKey", Shift: "shiftKey" } as const;

// The key event a chord produces: macOS types another character with Option, so only the
// physical key (code) names the letter then.
function press(shortcut: string, platform: string, extra?: "metaKey" | "ctrlKey" | "altKey" | "shiftKey") {
  const parts = shortcut.split("-");
  const name = parts.pop() ?? "";
  const letter = name.length === 1;
  const event = {
    ...key(name),
    code: letter ? `Key${name.toUpperCase()}` : name,
    keyCode: letter ? name.toUpperCase().charCodeAt(0) : 0,
  };
  for (const part of parts) {
    const flag = part === "Mod" ? (/Mac/.test(platform) ? "metaKey" : "ctrlKey") : MODIFIERS[part as "Alt"];
    event[flag] = true;
  }
  if (extra) event[extra] = true;
  if (event.altKey && /Mac/.test(platform) && name.length === 1) event.key = "†";
  return event;
}

const matching = (event: ReturnType<typeof press>, platform: string) =>
  ALL_ACTIONS.filter((candidate) =>
    actionShortcuts(candidate, platform).some((shortcut) => matchesShortcut(event, shortcut, platform)),
  ).map((candidate) => candidate.id);

describe.each(["MacIntel", "Linux x86_64"])("block shortcuts on %s", (platform) => {
  const chords = ALL_ACTIONS.flatMap((candidate) =>
    actionShortcuts(candidate, platform).map((shortcut) => [candidate.id, shortcut] as const),
  );

  it.each(chords)("%s runs on %s and nothing else does", (id, shortcut) => {
    expect(matching(press(shortcut, platform), platform)).toEqual([id]);
  });

  it.each(chords)("%s does not run on %s with one more modifier", (id, shortcut) => {
    for (const extra of ["metaKey", "ctrlKey", "altKey", "shiftKey"] as const) {
      const event = press(shortcut, platform, extra);
      if (event[extra] && press(shortcut, platform)[extra]) continue;
      expect(matching(event, platform)).not.toContain(id);
    }
  });
});

describe("Gutenberg chords", () => {
  const remove = EDIT_BLOCK_ACTIONS.find((candidate) => candidate.id === "block.remove");
  const up = CORE_BLOCK_ACTIONS.find((candidate) => candidate.id === "block.moveUp");

  it("adds Gutenberg's move and remove chords next to ours", () => {
    expect(up && actionShortcuts(up, "MacIntel")).toEqual(["Alt-Shift-ArrowUp", "Mod-Shift-Alt-t"]);
    expect(remove && actionShortcuts(remove, "MacIntel")).toEqual(["Shift-Alt-z", "Ctrl-Alt-z"]);
    // Gutenberg's access modifier is Shift+Alt outside Apple devices: the same chord as ours.
    expect(remove && actionShortcuts(remove, "Linux x86_64")).toEqual(["Shift-Alt-z"]);
    expect(formatShortcut("Mod-Shift-Alt-t", "MacIntel")).toBe("⌘⇧⌥T");
  });

  it("reads the letter of the current layout, not the key's place on a US keyboard", () => {
    // Shift+Option+Z on a French AZERTY Mac: the Z key sits where US keyboards have W.
    const azerty = { ...key("¸", { shiftKey: true, altKey: true }), code: "KeyW", keyCode: 90 };
    expect(matchesShortcut(azerty, "Shift-Alt-z", "MacIntel")).toBe(true);
    expect(matchesShortcut(azerty, "Shift-Alt-w", "MacIntel")).toBe(false);
    // ⌘⌥Y on a German QWERTZ Mac: Y and Z are swapped.
    const qwertz = { ...key("¥", { metaKey: true, altKey: true }), code: "KeyZ", keyCode: 89 };
    expect(matchesShortcut(qwertz, "Mod-Alt-y", "MacIntel")).toBe(true);
    expect(matchesShortcut(qwertz, "Mod-Alt-z", "MacIntel")).toBe(false);
  });

  it("refuses an alias that another action already uses", () => {
    const actions = createBlockActions(CORE_BLOCK_ACTIONS);
    expect(() => actions.register({ ...action("block.other"), aliases: ["Mod-Shift-Alt-y"] })).toThrow(
      /taken by "block.moveDown"/,
    );
  });
});
