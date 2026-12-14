// WCAG 2.x contrast of two colours, for the Colour panel's warning when text and background fall
// under the AA ratio for body text (4.5:1). Colours are the theme's palette entries, written in hex;
// anything else has no ratio (null) and so no warning, rather than a wrong one. Alpha is ignored.

export const AA_RATIO = 4.5;

const HEX = /^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i;

export function parseHex(value: string): [number, number, number] | null {
  if (!HEX.test(value)) return null;
  const digits = value.slice(1);
  const long = digits.length <= 4 ? [...digits].map((digit) => digit + digit).join("") : digits;
  const channel = (index: number) => parseInt(long.slice(index * 2, index * 2 + 2), 16);
  return [channel(0), channel(1), channel(2)];
}

// Relative luminance of sRGB (WCAG 2.x definition).
function luminance([red, green, blue]: [number, number, number]): number {
  const linear = (channel: number) => {
    const unit = channel / 255;
    return unit <= 0.03928 ? unit / 12.92 : ((unit + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * linear(red) + 0.7152 * linear(green) + 0.0722 * linear(blue);
}

export function contrastRatio(first: string, second: string): number | null {
  const a = parseHex(first);
  const b = parseHex(second);
  if (!a || !b) return null;
  const [light, dark] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (light + 0.05) / (dark + 0.05);
}
