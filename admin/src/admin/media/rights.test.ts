import { describe, expect, it } from "vitest";
import { mm } from "./media-messages";
import { isDuplicate } from "./rights";
import type { Asset } from "./api";

const asset = (duplicates?: string[]): Asset => ({
  id: "a",
  filename: "a.png",
  mime_type: "image/png",
  size: 1,
  duplicates,
});

describe("duplicates of the library (F-MED-05)", () => {
  it("is a duplicate only when another file has the same content", () => {
    expect(isDuplicate(asset())).toBe(false);
    expect(isDuplicate(asset([]))).toBe(false);
    expect(isDuplicate(asset(["b"]))).toBe(true);
  });

  it("tells an upload that matches files already there", () => {
    expect(mm("media.uploaded.duplicate", { name: "sea.png", count: 2 })).toBe(
      "sea.png uploaded. It has the same content as 2 other file(s) of the library: see Duplicates only.",
    );
  });
});
