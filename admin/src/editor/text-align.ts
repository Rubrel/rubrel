import { Extension } from "@tiptap/core";

export const TEXT_ALIGNMENTS = ["left", "center", "right"] as const;
export type TextAlignment = (typeof TEXT_ALIGNMENTS)[number];

// Blocks whose text can be aligned, as in Gutenberg's paragraph and heading.
export const ALIGNABLE_BLOCKS = ["paragraph", "heading"];

const alignment = (value: unknown): TextAlignment | null =>
  TEXT_ALIGNMENTS.find((candidate) => candidate === value) ?? null;

// Text alignment is presentation: rendered as data-align for the theme's CSS, like column widths,
// never as an inline style (a CSP with nonces blocks style attributes), and dropped from Markdown.
// No shortcut: Ctrl+Shift+R, the usual one for right alignment, reloads the page outside macOS.
export const TextAlign = Extension.create({
  name: "textAlign",
  addGlobalAttributes() {
    return [
      {
        types: ALIGNABLE_BLOCKS,
        attributes: {
          textAlign: {
            default: null,
            parseHTML: (element: HTMLElement) =>
              alignment(element.getAttribute("data-align") ?? element.style.textAlign),
            renderHTML: (attrs: Record<string, unknown>) => {
              const value = alignment(attrs.textAlign);
              return value ? { "data-align": value } : {};
            },
          },
        },
      },
    ];
  },
});
