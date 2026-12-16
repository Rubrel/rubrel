import { describe, expect, it } from "vitest";
import { ariaShortcut, formatShortcut, HELP_SHORTCUTS, matchesShortcut, PALETTE_SHORTCUT } from ".";

const key = (init: Partial<KeyboardEvent>) => ({
  key: "",
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...init,
});

describe("F-RECH-01, F-AIDE-01: the admin's global keys", () => {
  it("names the keys of each platform", () => {
    expect(formatShortcut(PALETTE_SHORTCUT, "MacIntel")).toBe("⌘K");
    expect(formatShortcut(PALETTE_SHORTCUT, "Win32")).toBe("Ctrl+K");
    expect(formatShortcut(PALETTE_SHORTCUT, "Linux x86_64")).toBe("Ctrl+K");
    expect(HELP_SHORTCUTS.map((chord) => formatShortcut(chord, "MacIntel"))).toEqual(["⇧⌥H", "⌘/"]);
    expect(HELP_SHORTCUTS.map((chord) => formatShortcut(chord, "Win32"))).toEqual(["Shift+Alt+H", "Ctrl+/"]);
    expect(ariaShortcut(PALETTE_SHORTCUT, "MacIntel")).toBe("Meta+K");
    expect(ariaShortcut(PALETTE_SHORTCUT, "Win32")).toBe("Control+K");
  });

  it("opens the palette on the exact chord only, leaving a Mac's Ctrl+K to the text field", () => {
    const opens = (init: Partial<KeyboardEvent>, platform: string) =>
      matchesShortcut(key({ key: "k", ...init }), PALETTE_SHORTCUT, platform);
    expect(opens({ metaKey: true }, "MacIntel")).toBe(true);
    expect(opens({ ctrlKey: true }, "MacIntel")).toBe(false);
    expect(opens({ ctrlKey: true }, "Win32")).toBe(true);
    // Removing a link, and AltGr.
    expect(opens({ ctrlKey: true, shiftKey: true }, "Win32")).toBe(false);
    expect(opens({ ctrlKey: true, altKey: true }, "Win32")).toBe(false);
  });
});
