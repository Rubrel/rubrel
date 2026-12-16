import { describe, expect, it } from "vitest";
import type { Collection, Entry } from "../api";
import { actsFor, undoes } from "./actions";
import { EVERYTHING, filterOf } from "./list-view";

const all = { can_publish: true, can_delete: true } as Collection;
const writer = { can_publish: false, can_delete: false } as Collection;
const of = (status: string, more: Partial<Entry> = {}): Entry => ({ id: "e", status, ...more });
const live = of("published", { published_revision: 1 });

describe("ADR-0089, F-EDIT-03: what a list offers to do to an entry", () => {
  it("follows the workflow", () => {
    expect(actsFor(all, of("draft"))).toEqual(["publish", "submit", "archive", "delete"]);
    expect(actsFor(all, of("in_review"))).toEqual(["publish", "return", "archive", "delete"]);
    expect(actsFor(all, live)).toEqual(["unpublish", "archive", "delete"]);
    expect(actsFor(all, of("archived"))).toEqual(["unarchive", "delete"]);
    expect(actsFor(all, { ...live, has_unpublished_changes: true })).toContain("publish");
  });

  it("never offers to put online or take offline without the publish right", () => {
    expect(actsFor(writer, of("draft"))).toEqual(["submit", "archive"]);
    expect(actsFor(writer, live)).toEqual([]);
    expect(actsFor(writer, of("scheduled"))).toEqual([]);
  });

  it("offers to undo only what comes back exactly: the archiving of drafts", () => {
    expect(undoes("archive", [of("draft")])).toBe("unarchive");
    expect(undoes("archive", [of("draft"), live])).toBeUndefined();
    expect(undoes("archive", [of("in_review")])).toBeUndefined();
    expect(undoes("publish", [of("draft")])).toBeUndefined();
  });

  it("asks the server for the view in one filter", () => {
    const shape = { fields: [], seo: false };
    expect(filterOf(EVERYTHING, shape)).toBeUndefined();
    const view = { ...EVERYTHING, status: "draft", query: " ink ", terms: '{"topic":"t1"}' };
    expect(JSON.parse(filterOf(view, shape) as string)).toEqual({
      topic: "t1",
      status: "draft",
      slug: { contains: "ink" },
    });
  });
});
