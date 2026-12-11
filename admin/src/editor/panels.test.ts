import { describe, expect, it } from "vitest";
import { matchesShortcut } from "./block-actions";
import { PANELS } from "./panels";

// Spec: ADR-0037 (document overview panel, opened from the top bar or the keyboard).
const key = (
  key: string,
  code: string,
  mods: Partial<Record<"metaKey" | "ctrlKey" | "altKey" | "shiftKey", boolean>>,
) => ({
  key,
  code,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...mods,
});

describe("document overview shortcut", () => {
  const shortcut = PANELS.find((panel) => panel.id === "overview")?.shortcut ?? "";

  it("is Alt+Shift+O on every platform, by physical key on macOS where Alt types another letter", () => {
    expect(matchesShortcut(key("O", "KeyO", { altKey: true, shiftKey: true }), shortcut, "Win32")).toBe(true);
    expect(matchesShortcut(key("Ø", "KeyO", { altKey: true, shiftKey: true }), shortcut, "MacIntel")).toBe(
      true,
    );
    expect(matchesShortcut(key("O", "KeyO", { shiftKey: true }), shortcut, "MacIntel")).toBe(false);
  });
});
