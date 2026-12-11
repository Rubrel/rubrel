import type { BlockDocument } from "../editor";

const p = (text: string): BlockDocument => ({ type: "paragraph", content: [{ type: "text", text }] });

// A long page for the latency gate (ADR 0037 spike criterion 7): `sections` sections, each with a
// heading, text, two columns of text, a theme block, a table, two buttons and a list.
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
        // Lot E blocks: a table and buttons, whose text is edited in place.
        {
          type: "table",
          content: [
            ["Item", "Price"],
            [`Brick ${i}`, "2"],
            ["Lime", "3"],
          ].map((cells) => ({
            type: "tableRow",
            content: cells.map((text) => ({ type: "tableCell", content: [{ type: "text", text }] })),
          })),
        },
        {
          type: "buttons",
          content: ["Visit", "Read more"].map((label) => ({
            type: "button",
            attrs: { url: "/visit" },
            content: [{ type: "text", text: label }],
          })),
        },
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
