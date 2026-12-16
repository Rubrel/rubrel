import { describe, expect, test } from "vitest";
import {
  allowed,
  changed,
  moved,
  neighbour,
  newLink,
  positionOf,
  problemPosition,
  toStored,
  type Link,
} from "./tree";

// Spec: F-CONT-07: a menu is reordered with buttons, three levels deep at most.

const tree = () => ["a", "b", "c"].map((label) => newLink({ label, url: `/${label}` }));
const shape = (links: Link[]): string =>
  links.map((l) => l.label + (l.children.length ? `(${shape(l.children)})` : "")).join(" ");

describe("menu tree", () => {
  test("moves links among their siblings and across levels", () => {
    let links = tree();
    const [a, b, c] = links.map((l) => l.key) as [number, number, number];
    expect(shape(moved(links, b, "up"))).toBe("b a c");
    expect(shape(moved(links, b, "down"))).toBe("a c b");
    links = moved(links, b, "indent");
    expect(shape(links)).toBe("a(b) c");
    expect(positionOf(links, b)).toBe("1.1");
    links = moved(links, c, "indent");
    expect(shape(links)).toBe("a(b c)");
    links = moved(links, c, "indent");
    expect(shape(links)).toBe("a(b(c))");
    expect(allowed(links, c)).toMatchObject({ indent: false, child: false, outdent: true });
    // The subtree is already as deep as a menu goes.
    expect(allowed(links, a)).toMatchObject({ up: false, down: false, indent: false, outdent: false });
    expect(shape(moved(links, b, "outdent"))).toBe("a b(c)");
    expect(shape(moved(links, b, "remove"))).toBe("a");
    expect(shape(links)).toBe("a(b(c))");
  });

  test("keeps a whole subtree within three levels", () => {
    let links = tree();
    const [, b, c] = links.map((l) => l.key) as [number, number, number];
    links = moved(links, c, "indent");
    expect(allowed(links, b).indent).toBe(true);
    links = moved(links, c, "child");
    expect(allowed(links, b).indent).toBe(false);
  });

  test("adds, changes and names links", () => {
    let links = tree().slice(0, 1);
    const [a] = links.map((l) => l.key) as [number];
    links = moved(links, a, "child");
    const child = links[0]?.children[0] as Link;
    links = changed(links, child.key, { entry: "e1" });
    expect(toStored(links)).toEqual([{ label: "a", url: "/a", children: [{ entry: "e1" }] }]);
    expect(neighbour(links, child.key)).toBe(a);
    const all = tree();
    const [x, y, z] = all.map((l) => l.key) as [number, number, number];
    expect(neighbour(all, x)).toBe(y);
    expect(neighbour(all, z)).toBe(y);
    expect(neighbour(all.slice(0, 1), x)).toBeUndefined();
    expect(problemPosition("/data/items/1/children/0/url")).toBe("2.1");
    expect(problemPosition("/data/items")).toBeUndefined();
  });
});
