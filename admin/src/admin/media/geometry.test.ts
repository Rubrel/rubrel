import { describe, expect, it } from "vitest";
import { automaticCrop, fitCrop } from "./geometry";

// Spec: F-MED-03: the admin draws crops the server accepts, the same automatic ones (core/media).
const photo = { width: 2400, height: 1200 };

describe("crop geometry", () => {
  it("cuts the largest box of the format around the focal point", () => {
    expect(automaticCrop(photo, "square", { x: 0.9, y: 0.1 })).toEqual({
      x: 1200,
      y: 0,
      width: 1200,
      height: 1200,
    });
    expect(automaticCrop({ width: 1000, height: 3000 }, "wide", { x: 0.5, y: 0 })).toEqual({
      x: 0,
      y: 0,
      width: 1000,
      height: 563,
    });
  });

  it("keeps a typed crop inside the image and in its format", () => {
    expect(fitCrop(photo, "square", { x: 9000, y: -5, width: 9000, height: 1 })).toEqual({
      x: 1200,
      y: 0,
      width: 1200,
      height: 1200,
    });
    expect(fitCrop(photo, "portrait", { x: 10, y: 10, width: 300, height: 1 })).toEqual({
      x: 10,
      y: 10,
      width: 300,
      height: 400,
    });
  });
});
