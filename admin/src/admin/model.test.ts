import { describe, expect, it } from "vitest";
import { blueprintOf, defaultModel, shapeOf, shown, slugify, type Model } from "./model";

// Spec: F-CONT-02, F-CONT-05, ADR-0050.

const events: Model = {
  blueprints: [
    {
      key: "talk",
      fields: [
        { key: "title", type: "text" },
        { key: "body", type: "blocks" },
        { key: "extra", type: "blocks" },
      ],
    },
    { key: "meetup", fields: [{ key: "venue", type: "text" }] },
  ],
};

describe("the content model", () => {
  it("gives an entry the blueprint it names, or the first", () => {
    expect(blueprintOf(events, { _blueprint: "meetup" }).key).toBe("meetup");
    expect(blueprintOf(events, { _blueprint: "gone" }).key).toBe("talk");
    expect(blueprintOf(events).key).toBe("talk");
  });

  it("puts the title and the first document at the head", () => {
    const shape = shapeOf(events);
    expect([shape.title?.key, shape.document, shape.fields.map((f) => f.key)]).toEqual([
      "title",
      "body",
      ["extra"],
    ]);
    expect(shapeOf(events, { _blueprint: "meetup" }).document).toBeUndefined();
  });

  it("shows a conditional field while its condition holds", () => {
    const venue = { key: "venue", type: "text", when: { field: "onsite", equals: true } };
    expect(shown(venue, { onsite: true })).toBe(true);
    expect(shown(venue, {})).toBe(false);
    expect(shown({ type: "text" }, {})).toBe(true);
  });

  it("starts a collection with a title and a document", () => {
    expect(shapeOf(defaultModel("Title", "Content"))).toMatchObject({ document: "body", fields: [] });
  });

  it("makes slugs", () => {
    expect(slugify("  Notes d'été ! ")).toBe("notes-d-ete");
  });
});
