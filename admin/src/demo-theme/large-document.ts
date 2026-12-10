import type { BlockDocument } from "../editor";

const p = (text: string): BlockDocument => ({ type: "paragraph", content: [{ type: "text", text }] });

// A long page for the latency gate (ADR 0037 spike criterion 7): `sections` sections, each with a
// heading, text, two columns of text, a theme block and a list. Ten blocks per section.
export function largeDocument(sections = 20): BlockDocument {
  const content: BlockDocument[] = [];
  for (let i = 1; i <= sections; i++) {
    content.push({
      type: "section",
      content: [
        { type: "heading", attrs: { level: 2 }, content: [{ type: "text", text: `Section ${i}` }] },
        p(`Introduction of section ${i}, long enough to wrap over more than one line in the editor frame.`),
        {
          type: "columns",
          content: [
            { type: "column", content: [p(`Left column ${i}`), p("More text on the left.")] },
            { type: "column", content: [p(`Right column ${i}`)] },
          ],
        },
        { type: "hero", attrs: { headline: `Hero ${i}`, tone: "paper" } },
        {
          type: "bulletList",
          content: [
            { type: "listItem", content: [p("First point")] },
            { type: "listItem", content: [p("Second point")] },
          ],
        },
      ],
    });
  }
  return { type: "doc", content };
}
