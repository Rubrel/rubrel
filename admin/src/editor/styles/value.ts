// The grammar of stored style values (ADR 0042, docs/specs/Block-styles.md section 4): a token name,
// a custom length or a custom hexadecimal colour, told apart by their first character. The twin of
// core/styles/value.go, tested on the shared corpus testdata/styles/values.json. No CSS function,
// keyword or space is ever accepted.

// The patterns repeat core/styles.NamePattern, LengthPattern and ColorPattern.
export const NAME_PATTERN = /^[a-z][a-z0-9-]{0,39}$/;
export const LENGTH_PATTERN = /^-?(?:0|[0-9]{1,4}(?:\.[0-9]{1,3})?(?:px|rem|em|%|vh|vw|svh|ch))$/;
export const COLOR_PATTERN = /^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/;

export type StyleValue =
  | { kind: "token"; name: string }
  | { kind: "length"; number: number; unit: string }
  | { kind: "color"; hex: string };

const LENGTH_PARTS = /^(-?[0-9.]+)([a-z%]*)$/;

// The parsed value, or null when the string is none of the three forms.
export function parseValue(raw: string): StyleValue | null {
  if (NAME_PATTERN.test(raw)) return { kind: "token", name: raw };
  if (LENGTH_PATTERN.test(raw)) {
    const parts = LENGTH_PARTS.exec(raw) as RegExpExecArray;
    return { kind: "length", number: Number(parts[1]), unit: parts[2] ?? "" };
  }
  if (COLOR_PATTERN.test(raw)) return { kind: "color", hex: raw.slice(1).toLowerCase() };
  return null;
}

// The value written back in its canonical stored form ("1.500rem" is "1.5rem", "-0" is "0").
export function formatValue(value: StyleValue): string {
  switch (value.kind) {
    case "token":
      return value.name;
    case "length":
      // JavaScript prints -0 as "0", as Go's "never -0" rule asks.
      return `${value.number === 0 ? 0 : value.number}${value.unit}`;
    case "color":
      return `#${value.hex}`;
  }
}

export const isCustom = (value: StyleValue) => value.kind !== "token";
