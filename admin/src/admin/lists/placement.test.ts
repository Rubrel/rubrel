import { describe, expect, it } from "vitest";
import { allowed, arranged, depthOf, normalized, placeOf, planned, type Row } from "./placement";

// Spec: F-CONT-01, F-CONT-06, ADR-0082: the moves of the ordering screen.

const row = (id: string, parent = ""): Row => ({
  id,
  name: id.toUpperCase(),
  parent,
});
const ids = (rows: Row[]) => rows.map((r) => r.id).join(" ");

// a (a1 (a1x) a2) b c
const rows = arranged([row("a"), row("a1", "a"), row("a1x", "a1"), row("a2", "a"), row("b"), row("c")]);

describe("the display order", () => {
  it("is depth first, each level in the order of the array", () => {
    expect(ids(rows)).toBe("a a1 a1x a2 b c");
    expect(ids(arranged([row("b"), row("a"), row("a1", "a")]))).toBe("b a a1");
  });

  it("gives each row its depth", () => {
    expect(rows.map((r) => depthOf(rows, r.id))).toEqual([0, 1, 2, 1, 0, 0]);
  });

  it("makes a root of a row whose parent is not listed, and of every row in a flat collection", () => {
    expect(normalized([row("x", "gone"), row("y", "x")], true).map((r) => r.parent)).toEqual(["", "x"]);
    expect(normalized([row("x", "gone"), row("y", "x")], false).map((r) => r.parent)).toEqual(["", ""]);
  });
});

describe("what may be moved", () => {
  it("stops at the ends of a list of siblings", () => {
    expect(allowed(rows, "a", true)).toEqual({
      up: false,
      down: true,
      indent: false,
      outdent: false,
    });
    expect(allowed(rows, "c", true)).toEqual({
      up: true,
      down: false,
      indent: true,
      outdent: false,
    });
    expect(allowed(rows, "a1x", true)).toEqual({
      up: false,
      down: false,
      indent: false,
      outdent: true,
    });
    expect(allowed(rows, "a2", true)).toEqual({
      up: true,
      down: false,
      indent: true,
      outdent: true,
    });
  });

  it("never indents a flat collection, and knows no stranger", () => {
    expect(allowed(rows, "c", false)).toMatchObject({
      indent: false,
      outdent: false,
    });
    expect(allowed(rows, "nobody", true)).toEqual({
      up: false,
      down: false,
      indent: false,
      outdent: false,
    });
  });
});

describe("a move", () => {
  it("swaps with a sibling, and takes the children along", () => {
    const down = planned(rows, "a", "down");
    expect(ids(down.rows)).toBe("b a a1 a1x a2 c");
    expect(down.siblings).toEqual(["b", "a", "c"]);
    expect(down.parent).toBeUndefined();
    const up = planned(rows, "a2", "up");
    expect(ids(up.rows)).toBe("a a2 a1 a1x b c");
    expect(up.siblings).toEqual(["a2", "a1"]);
  });

  it("indents under the previous sibling, at the end of its children", () => {
    const plan = planned(rows, "b", "indent");
    expect(ids(plan.rows)).toBe("a a1 a1x a2 b c");
    expect(plan.rows.find((r) => r.id === "b")?.parent).toBe("a");
    expect(plan).toMatchObject({ parent: "a", siblings: ["a1", "a2", "b"] });
  });

  it("outdents to just after the row it leaves", () => {
    const plan = planned(rows, "a1", "outdent");
    expect(ids(plan.rows)).toBe("a a2 a1 a1x b c");
    expect(plan).toMatchObject({ parent: "", siblings: ["a", "a1", "b", "c"] });
    const deep = planned(rows, "a1x", "outdent");
    expect(deep).toMatchObject({ parent: "a", siblings: ["a1", "a1x", "a2"] });
  });

  it("is undone by its opposite", () => {
    const there = planned(rows, "c", "up").rows;
    expect(ids(planned(there, "c", "down").rows)).toBe(ids(rows));
    const deeper = planned(rows, "b", "indent").rows;
    expect(ids(planned(deeper, "b", "outdent").rows)).toBe("a a1 a1x a2 b c");
  });

  it("says where a row stands among its siblings", () => {
    expect(placeOf(rows, "a2")).toEqual({ number: 2, count: 2 });
    expect(placeOf(rows, "c")).toEqual({ number: 3, count: 3 });
  });
});
