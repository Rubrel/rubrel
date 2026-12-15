import { describe, expect, it } from "vitest";
import { guardLeave, href, mayLeave, routeOf } from "./router";

// Spec: ADR-0046: the admin's screens are hash routes.
describe("admin routes", () => {
  it("reads back the links it writes", () => {
    expect(routeOf("")).toEqual({ screen: "home" });
    expect(routeOf(href.home)).toEqual({ screen: "home" });
    expect(routeOf("#/nowhere")).toEqual({ screen: "collections" });
    expect(routeOf(href.collections)).toEqual({ screen: "collections" });
    expect(routeOf(href.newCollection)).toEqual({ screen: "newCollection" });
    expect(routeOf(href.entries("a b"))).toEqual({ screen: "entries", collection: "a b" });
    expect(routeOf(href.entry("articles", "42"))).toEqual({
      screen: "entry",
      collection: "articles",
      id: "42",
    });
  });

  it("asks the screen with unsaved work before leaving it", async () => {
    const release = guardLeave(async () => false);
    expect(await mayLeave()).toBe(false);
    release();
    expect(await mayLeave()).toBe(true);
  });
});
