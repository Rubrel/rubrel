// How a schema's or a theme's stored values read in the inspector: never as raw token strings.

// "space-between" reads "Space between", "display" "Display"; fractions and numbers stay.
export function humanize(value: string | number): string {
  const words = String(value).replace(/([a-z])-(?=[a-z])/g, "$1 ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

const STEPS = ["2XS", "XS", "S", "M", "L", "XL", "2XL", "3XL"];
const SIZE_NAME = /^(sm|md|lg|\d?x{1,2}[sl])$/;
const SHORT_SIZE: Record<string, string> = { sm: "S", md: "M", lg: "L" };
// A scale of one step says it in a word: a lone "S" reads as nothing.
const LONE_SIZE: Record<string, string> = { sm: "Small", md: "Medium", lg: "Large" };

type Token = { name: string; title?: string };

// Short names for the steps of a scale: the theme's titles when it gives them; sizes ("sm", "xl")
// and words ("tight") as written; numbered steps ("space-6") by their place, XS to 2XL.
export function tokenLabels(scale: readonly Token[]): string[] {
  const numbered = scale.some((token) => /\d$/.test(token.name));
  const from = scale.length > 5 ? 1 : 2;
  return scale.map((token, index) => {
    if (token.title) return token.title;
    if (scale.length === 1) return LONE_SIZE[token.name] ?? humanize(token.name);
    if (SIZE_NAME.test(token.name)) return SHORT_SIZE[token.name] ?? token.name.toUpperCase();
    return (numbered && STEPS[from + index]) || humanize(token.name);
  });
}
