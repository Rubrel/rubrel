import { describe, expect, it } from "vitest";
import { undescribedImages } from "./alt-text";

const image = (attrs: object) => ({ type: "image", attrs });

describe("undescribedImages", () => {
  it("lists the images that are neither described nor decorative, nested ones included", () => {
    const body = {
      type: "doc",
      content: [
        image({ asset: "a1", alt: "  " }),
        image({ asset: "a2", alt: "A harbour" }),
        image({ asset: "a3", decorative: true }),
        { type: "gallery", content: [image({ asset: "a4" }), image({ asset: "a1" })] },
        image({ asset: "" }),
        { type: "file", attrs: { asset: "a5" } },
      ],
    };
    expect(undescribedImages({ title: "T", cover: "a6", body })).toEqual(["a1", "a4", "a1"]);
  });

  it("finds nothing in data without a document", () => {
    expect(undescribedImages({ title: "T", tags: ["image"], none: null })).toEqual([]);
  });
});
