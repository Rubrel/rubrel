import { describe, expect, it } from "vitest";
import { oneLine } from "./inline-text";

// Spec: ADR-0040 (a "text" prop is one line, held to the schema's maxLength).
describe("oneLine", () => {
  it("turns line breaks into spaces", () => {
    expect(oneLine("a\nb\r\nc\u2028d")).toBe("a b c d");
  });

  it("cuts at maxLength counted in code points, never in the middle of one", () => {
    expect(oneLine("abcdef", 3)).toBe("abc");
    expect(oneLine("a😀b😀c", 3)).toBe("a😀b");
    expect(oneLine("ab", 3)).toBe("ab");
  });
});
