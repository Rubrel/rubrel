import { createElement } from "react";
import { ICONS } from "./icon-module";

// The icon of a name (icon-set.ts), at the design system's stroke (ADR 0028). Always decorative: the
// control or the text beside it carries the name. Until the set has loaded, an empty box of the same
// size holds its place, so nothing moves.
export function Icon({ name, size = 20 }: { name: string; size?: number }) {
  const set = ICONS.use();
  const Glyph = set && (set.ICON_SET[name] ?? set.ICON_SET.box);
  return Glyph ? (
    createElement(Glyph, { "aria-hidden": true, size, strokeWidth: 1.5, className: "rubrel-icon" })
  ) : (
    <span aria-hidden="true" className="rubrel-icon" style={{ inlineSize: size, blockSize: size }} />
  );
}
