import { describe, expect, it } from "vitest";
import type { Field } from "../model";
import { routeOf } from "../router";
import { helped, screenName, type HelpCatalog } from "./catalog";

// Spec: F-AIDE-01, ADR 0079.
const catalog: HelpCatalog = {
  locale: "en",
  seen: [],
  entries: {
    "field.articles.title": { hint: "Served hint.", tooltip: "Served tip." },
    "field.articles.author.name": { tooltip: "Their full name." },
  },
};

const fields: Field[] = [
  { key: "title", type: "text", help: "Schema help." },
  { key: "summary", type: "text", help: "Kept." },
  { key: "author", type: "group", fields: [{ key: "name", type: "text" }] },
  { type: "set" },
];

describe("the served help reaches the fields of a collection", () => {
  it("takes the served hint and tooltip, down into groups", () => {
    const got = helped(catalog, "articles", fields);
    expect(got[0]).toMatchObject({ help: "Served hint.", tip: "Served tip." });
    expect(got[1]).toMatchObject({ help: "Kept.", tip: undefined });
    expect(got[2]?.fields?.[0]).toMatchObject({ tip: "Their full name." });
    expect(got[3]).toBe(fields[3]);
  });

  it("leaves the fields alone while the help is not there", () => {
    expect(helped(undefined, "articles", fields)).toBe(fields);
  });
});

describe("a screen is named by its key", () => {
  it.each([
    ["#/collections", "collections"],
    ["#/collections/articles/e1", "entry"],
    ["#/menus", "menus"],
    ["#/help", "help"],
  ])("%s", (hash, name) => expect(screenName(routeOf(hash))).toBe(name));
});
