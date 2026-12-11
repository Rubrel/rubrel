import { describe, expect, it } from "vitest";
import {
  ariaShortcut,
  CORE_BLOCK_ACTIONS,
  createBlockActions,
  formatShortcut,
  matchesShortcut,
  type BlockAction,
} from "./block-actions";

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
