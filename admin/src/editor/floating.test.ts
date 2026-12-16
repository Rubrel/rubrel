import { describe, expect, it } from "vitest";
import { place, pointBox } from "./floating";

const view = { width: 400, height: 300 };
const size = { width: 100, height: 120 };

describe("floating placement", () => {
  it("opens under its anchor, start edges lined up", () => {
    expect(place(pointBox(50, 40), size, view)).toEqual({ left: 50, top: 44, height: 120 });
  });

  it("flips above when there is no room below", () => {
    expect(place(pointBox(50, 280), size, view)).toEqual({ left: 50, top: 156, height: 120 });
  });

  it("shifts to stay inside the window, from either edge", () => {
    expect(place(pointBox(390, 40), size, view).left).toBe(292);
    expect(place(pointBox(0, 40), size, view, { align: "end" }).left).toBe(8);
  });

  it("caps its height to the larger side when neither holds it", () => {
    const tall = { width: 100, height: 900 };
    expect(place(pointBox(50, 40), tall, view)).toMatchObject({ top: 44, height: 248 });
    expect(place(pointBox(50, 260), tall, view)).toMatchObject({ top: 8, height: 248 });
  });

  it("covers its anchor rather than open in a sliver", () => {
    const box = place(pointBox(50, 150), { width: 100, height: 900 }, view);
    expect(box.height).toBe(160);
    expect(box.top + box.height).toBeLessThanOrEqual(292);
  });

  it("opens beside its anchor, on the other side without room", () => {
    const button = { top: 40, bottom: 72, left: 40, right: 72 };
    expect(place(button, size, view, { side: "right" })).toMatchObject({ left: 76, top: 40 });
    const edge = { ...button, left: 340, right: 372 };
    expect(place(edge, size, view, { side: "right" }).left).toBe(236);
  });

  it("opens above its anchor when asked to, and under it without room", () => {
    const size = { width: 200, height: 100 };
    const view = { width: 800, height: 600 };
    const low = { top: 300, bottom: 320, left: 40, right: 60 };
    expect(place(low, size, view, { side: "top" }).top).toBe(196);
    expect(place({ ...low, top: 20, bottom: 40 }, size, view, { side: "top" }).top).toBe(44);
  });

  it("is never wider than the window", () => {
    expect(place(pointBox(50, 40), { width: 900, height: 20 }, view).left).toBe(8);
  });
});
