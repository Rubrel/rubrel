import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { registerDemoTheme } from "../demo-theme";
import { demoComponents } from "../demo-theme/components";
import { createBlockRegistry } from "./registry";
import { renderDocument, toMarkdown } from "./server";
import type { BlockDocument } from "./types";

// Spec: ADR-0037 (same JSON renders server-side in React and exports to Markdown, layout included),
// ADR-0022 (negotiated Markdown).
const registry = createBlockRegistry();
registerDemoTheme(registry);

const p = (text: string): BlockDocument => ({ type: "paragraph", content: [{ type: "text", text }] });
const page: BlockDocument = {
  type: "doc",
  content: [
    { type: "heading", attrs: { level: 1 }, content: [{ type: "text", text: "Earth houses" }] },
    {
      type: "section",
      attrs: { style: { color: { background: "ink" } } },
      content: [
        {
          type: "hero",
          attrs: {
            headline: "Build with *earth*",
            intro: [{ type: "text", text: "Raw and local." }],
            ctaLabel: "Visit",
            ctaUrl: "https://example.test/visit",
            variant: "ink",
          },
        },
        {
          type: "columns",
          content: [
            { type: "column", attrs: { width: "1/3" }, content: [p("Left")] },
            { type: "column", attrs: { width: "2/3" }, content: [p("Right")] },
          ],
        },
      ],
    },
  ],
};

describe("renderDocument", () => {
  it("renders layout blocks and theme components on the server", () => {
    const html = renderToString(<>{renderDocument(page, registry, demoComponents)}</>);
    expect(html).toContain("<h1");
    expect(html).toMatch(/<div[^>]*data-block="section"[^>]*>/);
    expect(html).toMatch(/data-block="columns".*Left.*Right/s);
    // The front gets the widths chosen in the editor.
    expect(html).toMatch(/data-width="1\/3".*Left.*data-width="2\/3".*Right/s);
    expect(html).toContain('<section class="hero" data-variant="ink"');
    expect(html).toContain('<a href="https://example.test/visit">Visit</a>');
  });

  it("never renders an unsafe link", () => {
    const unsafe: BlockDocument = {
      type: "doc",
      content: [{ type: "hero", attrs: { headline: "x", ctaLabel: "Click", ctaUrl: "javascript:alert(1)" } }],
    };
    const html = renderToString(<>{renderDocument(unsafe, registry, demoComponents)}</>);
    expect(html).not.toContain("javascript:");
    expect(html).not.toContain("<a");
  });
});

describe("toMarkdown", () => {
  it("exports layout in reading order and theme blocks through their Markdown roles", () => {
    expect(toMarkdown(page, registry)).toBe(
      [
        "# Earth houses",
        "## Build with \\*earth\\*",
        "Raw and local.",
        "[Visit](<https://example.test/visit>)",
        "Left",
        "Right",
      ].join("\n\n"),
    );
  });

  it("drops unsafe links and presentation props", () => {
    const md = toMarkdown(
      {
        type: "doc",
        content: [
          {
            type: "hero",
            attrs: { headline: "Hi", ctaLabel: "Go", ctaUrl: "data:text/html,x", variant: "ink" },
          },
        ],
      },
      registry,
    );
    expect(md).toBe("## Hi");
  });
});
