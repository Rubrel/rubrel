import { describe, expect, it } from "vitest";
import { changesBetween, textOf } from "./revision-text";

// Spec: F-EDIT-04, comparing revisions.
describe("textOf", () => {
  const text = (value: string) => ({ type: "text", text: value });

  it("reads the words of a document, one block a line, theme block text included", () => {
    const blocks = [
      {
        type: "hero",
        attrs: { id: "b1", title: "Welcome", level: 2, intro: [text("An "), text("opening")] },
      },
      { type: "paragraph", content: [text("Hello "), text("world")] },
      { type: "paragraph" },
    ];
    expect(textOf(blocks)).toBe("Welcome\nAn opening\nHello world");
  });

  it("writes scalars as they are and other objects as JSON", () => {
    expect([textOf(3), textOf(false), textOf(undefined)]).toEqual(["3", "false", ""]);
    expect(textOf({ a: 1 })).toBe('{"a":1}');
  });

  it("lists the fields that differ, whatever the order of their keys", () => {
    expect(changesBetween({ a: 1, b: { c: 1, d: 2 } }, { a: 2, b: { d: 2, c: 1 } })).toEqual([
      { pointer: "/data/a", from: 1, to: 2 },
    ]);
  });
});
