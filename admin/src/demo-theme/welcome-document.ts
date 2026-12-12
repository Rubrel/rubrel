import type { BlockDocument } from "../editor";

// The page the demo opens on: a short tour of the editor written as content, one block of each kind,
// the way Gutenberg greets new users with a demo post. The text is our own.

type Mark = { type: string; attrs?: Record<string, unknown> };
type Inline = string | { text: string; marks: Mark[] };

const text = (parts: Inline[]): BlockDocument[] =>
  parts.map((part) =>
    typeof part === "string"
      ? { type: "text", text: part }
      : { type: "text", text: part.text, marks: part.marks },
  );
const bold = (value: string): Inline => ({ text: value, marks: [{ type: "bold" }] });
const italic = (value: string): Inline => ({ text: value, marks: [{ type: "italic" }] });
const code = (value: string): Inline => ({ text: value, marks: [{ type: "code" }] });
const link = (value: string, href: string): Inline => ({
  text: value,
  marks: [{ type: "link", attrs: { href } }],
});

const p = (...parts: Inline[]): BlockDocument => ({ type: "paragraph", content: text(parts) });
const h = (level: number, value: string): BlockDocument => ({
  type: "heading",
  attrs: { level },
  content: text([value]),
});
const list = (type: "bulletList" | "orderedList", items: Inline[][]): BlockDocument => ({
  type,
  content: items.map((parts) => ({ type: "listItem", content: [p(...parts)] })),
});

export function welcomeDocument(): BlockDocument {
  return {
    type: "doc",
    content: [
      h(1, "Welcome to the Rubrel editor"),
      p(
        "Everything on this page is a ",
        bold("block"),
        ": this paragraph, the heading above, the columns and the table below. Click any of them and its toolbar appears just above it; its settings open on the right.",
      ),
      {
        type: "hero",
        attrs: {
          headline: "Write once, publish everywhere",
          intro: [{ type: "text", text: "This banner is a theme block: click its text and type." }],
          ctaLabel: "Start writing",
          ctaUrl: "/",
        },
      },
      h(2, "Blocks you already know"),
      p(
        "Text blocks keep the shortcuts you are used to: type ",
        code("## "),
        " for a heading, ",
        code("- "),
        " for a list or ",
        code("> "),
        " for a quote. Select words to make them ",
        bold("bold"),
        ", ",
        italic("italic"),
        " or a ",
        link("link", "https://example.com"),
        ".",
      ),
      list("bulletList", [
        ["Press ", code("/"), " on an empty line to choose a block by name."],
        ["Use the ", bold("+"), " under a block to add one after it."],
        ["Drag a block by its handle, or move it with Alt+Shift and the arrow keys."],
      ]),
      {
        type: "blockquote",
        content: [p("A page is a stack of blocks: change one without breaking the others.")],
      },
      h(2, "Lay out a page"),
      p("Columns hold any blocks. Select a column to add another one next to it or change the widths."),
      {
        type: "columns",
        content: [
          {
            type: "column",
            content: [
              h(3, "Draft"),
              p("Write freely: every change is kept, and nothing is published until you say so."),
            ],
          },
          {
            type: "column",
            content: [
              h(3, "Review"),
              p("Teammates and site agents comment and suggest; you decide what goes live."),
            ],
          },
          {
            type: "column",
            content: [
              h(3, "Publish"),
              p("One click, or a date. The page is served fast, cached and accessible."),
            ],
          },
        ],
      },
      {
        type: "group",
        // Spacing from the theme's scale, picked in the Styles tab (ADR 0042).
        attrs: {
          style: {
            spacing: { padding: { top: "space-6", right: "space-6", bottom: "space-6", left: "space-6" } },
          },
        },
        content: [
          h(3, "Groups and sections"),
          p(
            "Wrap blocks in a group to give them shared spacing, then move them together. Open the Styles tab of its settings.",
          ),
        ],
      },
      h(2, "Structured content"),
      p("Tables, buttons and details are blocks too, edited in place."),
      {
        type: "table",
        content: [
          ["Block", "Shortcut"],
          ["Heading", "## then a space"],
          ["Bulleted list", "- then a space"],
          ["Quote", "> then a space"],
        ].map((cells) => ({
          type: "tableRow",
          content: cells.map((value) => ({ type: "tableCell", content: [{ type: "text", text: value }] })),
        })),
      },
      {
        type: "buttons",
        content: [
          { type: "button", attrs: { url: "/start", variant: "primary" }, content: text(["Get started"]) },
          { type: "button", attrs: { url: "/docs", variant: "secondary" }, content: text(["Read the docs"]) },
        ],
      },
      {
        type: "details",
        attrs: { summary: "What happens to this page?", open: false },
        content: [p("Nothing: it is a demo. Edit it, break it, reload the page to start again.")],
      },
      { type: "horizontalRule" },
      h(2, "For developers"),
      p("Every block is described by a JSON Schema; its settings form is generated from it:"),
      {
        type: "codeBlock",
        content: text(['{\n  "type": "object",\n  "properties": { "headline": { "type": "string" } }\n}']),
      },
      list("orderedList", [
        ["Describe the block in a schema."],
        ["Give it a component in your theme."],
        ["Editors find it in the inserter."],
      ]),
      { type: "spacer", attrs: { height: "space-6" } },
      p(italic("Happy writing!")),
    ],
  };
}
