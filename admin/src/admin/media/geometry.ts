import type { Ratio, Rect } from "./api";

// The server's crop geometry (core/media: Region), to show the automatic crop before one is drawn.

export const RATIOS: Ratio[] = ["square", "wide", "portrait"];

const VALUES: Record<Ratio, number> = { square: 1, wide: 16 / 9, portrait: 3 / 4 };

type Size = { width: number; height: number };

const clamp = (value: number, most: number) => Math.max(0, Math.min(value, most));

// The largest box of the ratio that fits the image.
function largest(size: Size, ratio: Ratio): Size {
  const want = VALUES[ratio];
  return size.width > want * size.height
    ? { width: Math.max(1, Math.round(want * size.height)), height: size.height }
    : { width: size.width, height: Math.max(1, Math.round(size.width / want)) };
}

export function automaticCrop(size: Size, ratio: Ratio, focal: { x: number; y: number }): Rect {
  const box = largest(size, ratio);
  return {
    x: clamp(Math.round(focal.x * size.width) - Math.floor(box.width / 2), size.width - box.width),
    y: clamp(Math.round(focal.y * size.height) - Math.floor(box.height / 2), size.height - box.height),
    ...box,
  };
}

// Keeps a typed crop in the image and in its format: the height follows the width.
export function fitCrop(size: Size, ratio: Ratio, rect: Rect): Rect {
  const most = largest(size, ratio).width;
  const width = Math.max(1, Math.min(Math.round(rect.width), most));
  const height = Math.max(1, Math.min(Math.round(width / VALUES[ratio]), size.height));
  return {
    x: clamp(Math.round(rect.x), size.width - width),
    y: clamp(Math.round(rect.y), size.height - height),
    width,
    height,
  };
}
