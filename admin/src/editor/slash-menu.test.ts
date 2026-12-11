import { describe, expect, it } from "vitest";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { createBlockRegistry } from "./registry";
import { createMenuStore, filterItems, slashItems } from "./slash-menu";

// Spec: ADR-0037 (`/` menu lists core blocks and registered blocks).
describe("slash menu items", () => {
  const registry = createBlockRegistry();
  registry.register(hero);
  const items = slashItems(registry);

  it("lists core blocks then registered blocks", () => {
    expect(items.map((item) => item.id)).toEqual(expect.arrayContaining(["heading2", "bulletList", "hero"]));
    expect(items.at(-1)?.content).toMatchObject({ type: "hero", attrs: { tone: "paper", fullWidth: false } });
  });

  it("filters by title, case-insensitively", () => {
    expect(filterItems(items, "HER").map((item) => item.id)).toEqual(["hero"]);
    expect(filterItems(items, "")).toHaveLength(items.length);
  });

  it("wraps the active option when moving", () => {
    const store = createMenuStore();
    store.set({ items: items.slice(0, 3), active: 0, rect: null, choose: () => undefined });
    store.move(-1);
    expect(store.get()?.active).toBe(2);
    store.move(1);
    expect(store.get()?.active).toBe(0);
  });
});
