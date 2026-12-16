// Plain inline props (x-rubrel-inline: "text", ADR 0040): what a region of the canvas may hold.

// A transaction that edits an inline prop in the canvas: the canvas styles and other observers treat it
// as typing (the block's classes do not change), and undo groups its keystrokes.
export const INLINE_EDIT = "rubrel-inline-edit";

// One line of text, as the schema's maxLength counts it (in code points, like JSON Schema). Line breaks
// and other separators become a space; a pasted block of text stays readable instead of running together.
export function oneLine(text: string, maxLength?: number): string {
  const line = text.replace(/[\r\n\u2028\u2029]+/g, " ");
  if (maxLength === undefined) return line;
  const points = Array.from(line);
  return points.length > maxLength ? points.slice(0, maxLength).join("") : line;
}
