import { describe, expect, it } from "vitest";
import { actionShortcuts, matchesShortcut } from "./block-actions";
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

  it("is Shift+Alt+O on every platform, by physical key on macOS where Alt types another letter", () => {
    expect(matchesShortcut(key("O", "KeyO", { altKey: true, shiftKey: true }), shortcut, "Win32")).toBe(true);
    expect(matchesShortcut(key("Ø", "KeyO", { altKey: true, shiftKey: true }), shortcut, "MacIntel")).toBe(
      true,
    );
    expect(matchesShortcut(key("O", "KeyO", { shiftKey: true }), shortcut, "MacIntel")).toBe(false);
  });
});

// Spec: ADR-0037, parity review C9: Gutenberg's access chord opens the overview too, matched exactly.
describe("document overview, Gutenberg's chord", () => {
  const overview = PANELS.find((panel) => panel.id === "overview");
  const chords = (platform: string) => (overview ? actionShortcuts(overview, platform) : []);
  const matches = (event: ReturnType<typeof key>, platform: string) =>
    chords(platform).some((shortcut) => matchesShortcut(event, shortcut, platform));

  it("adds Control+Option+O on macOS, which is the same chord as ours elsewhere", () => {
    expect(chords("MacIntel")).toEqual(["Shift-Alt-o", "Ctrl-Alt-o"]);
    expect(chords("Linux x86_64")).toEqual(["Shift-Alt-o"]);
    expect(matches(key("ø", "KeyO", { ctrlKey: true, altKey: true }), "MacIntel")).toBe(true);
  });

  it("ignores the chord with one more modifier", () => {
    const extra = { ctrlKey: true, altKey: true, shiftKey: true };
    expect(matches(key("Ø", "KeyO", extra), "MacIntel")).toBe(false);
    expect(matches(key("O", "KeyO", { ...extra, ctrlKey: true }), "Linux x86_64")).toBe(false);
    expect(matches(key("ø", "KeyO", { ctrlKey: true, altKey: true, metaKey: true }), "MacIntel")).toBe(false);
  });
});
