import { describe, expect, it } from "vitest";
import { regionStep } from "./regions";

// Spec: ADR-0037, K4 of docs/specs/Editor-Gutenberg-parity.md (G20, E16).
const key = (init: Partial<KeyboardEvent>) => ({
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  shiftKey: false,
  code: "",
  ...init,
});

describe("regionStep", () => {
  it("steps on Control+backquote, back with Shift, and on Control+Alt+N and P", () => {
    expect(regionStep(key({ ctrlKey: true, code: "Backquote" }) as never)).toBe(1);
    expect(regionStep(key({ ctrlKey: true, shiftKey: true, code: "Backquote" }) as never)).toBe(-1);
    expect(regionStep(key({ ctrlKey: true, altKey: true, code: "KeyN" }) as never)).toBe(1);
    expect(regionStep(key({ ctrlKey: true, altKey: true, code: "KeyP" }) as never)).toBe(-1);
  });

  it("leaves other chords alone, Command included", () => {
    expect(regionStep(key({ code: "Backquote" }) as never)).toBe(0);
    expect(regionStep(key({ ctrlKey: true, metaKey: true, code: "Backquote" }) as never)).toBe(0);
    expect(regionStep(key({ ctrlKey: true, code: "KeyN" }) as never)).toBe(0);
    expect(regionStep(key({ ctrlKey: true, altKey: true, shiftKey: true, code: "KeyN" }) as never)).toBe(0);
  });
});
