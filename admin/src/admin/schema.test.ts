import { describe, expect, it } from "vitest";
import { defaultSchema, shapeOf, slugify, valueOf, type ScalarField } from "./schema";

// Spec: F-CONT-01, F-CONT-04: the screens derive an entry's fields from the collection's schema.
describe("entry schema", () => {
  it("finds the title and the block document of a collection made in the admin", () => {
    const shape = shapeOf(defaultSchema());
    expect(shape.title?.required).toBe(true);
    expect(shape.document).toBe("body");
    expect(shape.fields).toEqual([]);
    expect(shape.others).toEqual([]);
  });

  it("offers scalar fields and keeps the others", () => {
    const shape = shapeOf({
      properties: {
        stars: { type: "integer", title: "Stars", description: "Out of five" },
        tags: { type: "array" },
        live: { type: "boolean" },
      },
    });
    expect(shape.title).toBeUndefined();
    expect(shape.document).toBeUndefined();
    expect(shape.fields.map((f) => [f.key, f.label, f.kind])).toEqual([
      ["stars", "Stars", "integer"],
      ["live", "live", "boolean"],
    ]);
    expect(shape.others).toEqual(["tags"]);
    expect(shapeOf({}).fields).toEqual([]);
  });

  it("converts control values to the field's type", () => {
    const field = (kind: ScalarField["kind"], options?: unknown[]) => ({
      key: "k",
      label: "k",
      kind,
      options,
      required: false,
    });
    expect(valueOf(field("integer"), "3")).toBe(3);
    expect(valueOf(field("number"), "")).toBeUndefined();
    expect(valueOf(field("boolean"), true)).toBe(true);
    expect(valueOf(field("string"), "")).toBe("");
    expect(valueOf(field("integer", [1, 2]), "2")).toBe(2);
    expect(valueOf(field("string", ["a"]), "")).toBeUndefined();
  });

  it("makes slugs the server accepts", () => {
    expect(slugify("  Été à la mer !  ")).toBe("ete-a-la-mer");
    expect(slugify("???")).toBe("");
  });
});
