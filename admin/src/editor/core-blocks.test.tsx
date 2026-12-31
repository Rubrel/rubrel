import { getSchema } from "@tiptap/core";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { coreExtensions } from "./extensions";
import { contentExpression } from "./nodes";
import { createBlockRegistry, newBlock } from "./registry";
import { parseBlockSchema } from "./schema";
import { renderDocument, toMarkdown } from "./server";
import type { BlockDocument } from "./types";

// Spec: ADR-0037 (core blocks from JSON Schema, rendered server-side and exported to Markdown);
// lot E of docs/specs/Editor-Gutenberg-parity.md (table, buttons, spacer, details).
const registry = createBlockRegistry();
const doc = (...content: BlockDocument[]): BlockDocument => ({ type: "doc", content });
const p = (text: string): BlockDocument => ({ type: "paragraph", content: [{ type: "text", text }] });
const html = (document: BlockDocument) => renderToString(<>{renderDocument(document, registry)}</>);
const md = (document: BlockDocument) => toMarkdown(document, registry);

const cell = (...content: BlockDocument[]): BlockDocument => ({ type: "tableCell", content });
const t = (text: string, marks?: BlockDocument["marks"]): BlockDocument => ({ type: "text", text, marks });
const row = (...cells: BlockDocument[]): BlockDocument => ({ type: "tableRow", content: cells });
const table = (attrs: Record<string, unknown>, ...rows: BlockDocument[]): BlockDocument => ({
  type: "table",
  attrs,
  content: rows,
});
const button = (label: string, attrs: Record<string, unknown> = {}): BlockDocument => ({
  type: "button",
  attrs,
  content: label ? [t(label)] : [],
});
const buttons = (...content: BlockDocument[]): BlockDocument => ({ type: "buttons", content });

describe("core block registry", () => {
  it("lists the new blocks in the insertion menu categories of Gutenberg", () => {
    const category = (name: string) => registry.get(name)?.["x-rubrel"].category;
    expect([category("table"), category("details")]).toEqual(["text", "text"]);
    expect([category("buttons"), category("spacer")]).toEqual(["layout", "layout"]);
    expect(registry.get("button")?.["x-rubrel"]).toMatchObject({ parent: "buttons", hidden: true });
  });

  it("creates a 2 × 2 table, a button in buttons and a paragraph in details", () => {
    const table = registry.get("table");
    const buttonsSchema = registry.get("buttons");
    const details = registry.get("details");
    if (!table || !buttonsSchema || !details) throw new Error("core blocks missing");
    expect(newBlock(registry, table).content).toEqual([
      { type: "tableRow", content: [{ type: "tableCell" }, { type: "tableCell" }] },
      { type: "tableRow", content: [{ type: "tableCell" }, { type: "tableCell" }] },
    ]);
    expect(newBlock(registry, buttonsSchema).content).toEqual([
      { type: "button", attrs: { url: "", newTab: false } },
    ]);
    expect(newBlock(registry, details).content).toEqual([{ type: "paragraph" }]);
  });
});

describe("schema vocabulary", () => {
  const block = (meta: object, properties: object = {}) => ({
    $id: "urn:test:x",
    title: "X",
    type: "object",
    additionalProperties: false,
    properties,
    "x-rubrel": { name: "x", category: "text", ...meta },
  });

  it("maps the text and table content kinds to node content", () => {
    expect(contentExpression(parseBlockSchema(block({ content: "text" })))).toBe("text*");
    expect(contentExpression(parseBlockSchema(block({ content: "table" })))).toBe("tableRow+");
  });

  it.each([
    ["an unknown content kind", block({ content: "rows" }), "x-rubrel.content"],
    ["an empty child list", block({ content: { only: [] } }), "x-rubrel.content"],
    [
      "an unknown Markdown role",
      block({}, { a: { type: "string", "x-rubrel-markdown": "bold" } }),
      "Markdown role",
    ],
  ])("rejects %s", (_case, raw, message) => {
    expect(() => parseBlockSchema(raw)).toThrow(message);
  });
});

describe("editor nodes", () => {
  const schema = getSchema(coreExtensions(registry));

  it("derives a plain-text button, a table of rows and cells, a container and a leaf", () => {
    expect(schema.nodes.button?.isTextblock).toBe(true);
    expect(schema.nodes.button?.spec.marks).toBe("");
    expect(schema.nodes.table?.spec.content).toBe("tableRow+");
    expect(schema.nodes.tableCell?.spec.content).toBe("inline*");
    expect(schema.nodes.details?.spec.content).toBe("block+");
    expect(schema.nodes.spacer?.isAtom).toBe(true);
  });

  it("drops an unsafe link from pasted HTML", () => {
    // The parse rule of the button, given a stand-in for the pasted element.
    const getAttrs = schema.nodes.button?.spec.parseDOM?.[0]?.getAttrs;
    const pasted = (url: string) =>
      getAttrs?.({
        getAttribute: (name: string) => (name === "data-url" ? url : null),
      } as unknown as HTMLElement);
    expect(pasted("javascript:alert(1)")).toMatchObject({ url: "" });
    expect(pasted("/go")).toMatchObject({ url: "/go" });
  });

  it("accepts documents holding the new blocks", () => {
    const node = schema.nodeFromJSON(
      doc(
        table({}, row(cell(t("a")), cell())),
        buttons(button("Go", { url: "/go" })),
        { type: "details", content: [p("x")] },
        { type: "spacer" },
      ),
    );
    expect(() => node.check()).not.toThrow();
  });
});

describe("table", () => {
  const data = table(
    { headerRow: true, caption: "Prices" },
    row(cell(t("Item")), cell(t("Price"))),
    row(cell(t("Earth "), t("brick", [{ type: "bold" }])), cell(t("2 | 3"))),
    row(cell(t("Lime"))),
  );

  it("renders a semantic table with a caption, a header and padded rows", () => {
    const out = html(doc(data));
    expect(out).toMatch(/<table[^>]*data-block="table"/);
    expect(out).toContain("<caption>Prices</caption>");
    expect(out).toContain('<thead><tr><th scope="col">Item</th><th scope="col">Price</th></tr></thead>');
    expect(out).toContain("<td>Earth <strong>brick</strong></td><td>2 | 3</td>");
    expect(out).toContain("<tr><td>Lime</td><td></td></tr>");
  });

  it("renders every row in the body without a header row", () => {
    const out = html(doc(table({ headerRow: false }, row(cell(t("a"))))));
    expect(out).not.toContain("<thead");
    expect(out).toContain("<tbody><tr><td>a</td></tr></tbody>");
  });

  it("exports a GFM table, its caption first, cells escaped and padded", () => {
    expect(md(doc(data))).toBe(
      [
        "Prices",
        "",
        "| Item | Price |",
        "| --- | --- |",
        "| Earth **brick** | 2 \\| 3 |",
        "| Lime |  |",
      ].join("\n"),
    );
  });

  it("exports an empty GFM header line without a header row, and line breaks as <br>", () => {
    const breaks = row(cell(t("one"), { type: "hardBreak" }, t("two")));
    expect(md(doc(table({ headerRow: false }, breaks)))).toBe("|  |\n| --- |\n| one<br>two |");
  });
});

describe("buttons", () => {
  const links = buttons(
    button("Visit", { url: "https://example.test/visit", variant: "outline", newTab: true }),
    button("Unsafe", { url: "javascript:alert(1)" }),
    button("No link"),
  );

  it("renders safe links only, with the style and the new tab rules", () => {
    const out = html(doc(links));
    expect(out).toMatch(/data-block="buttons"/);
    expect(out).toContain(
      '<a href="https://example.test/visit" target="_blank" rel="noopener noreferrer">Visit</a>',
    );
    expect(out).toContain('data-variant="outline"');
    expect(out).not.toContain("javascript:");
    expect(out).toContain("<span>Unsafe</span>");
  });

  it("exports links in Markdown, and the label alone when the link is missing or unsafe", () => {
    expect(md(doc(links))).toBe("[Visit](<https://example.test/visit>)\n\nUnsafe\n\nNo link");
  });

  it("escapes a label that looks like Markdown", () => {
    expect(md(doc(buttons(button("*Go* [now]", { url: "/go" }))))).toBe("[\\*Go\\* \\[now\\]](</go>)");
  });
});

describe("details", () => {
  const details: BlockDocument = {
    type: "details",
    attrs: { summary: "Shipping *times*", open: true },
    content: [p("Two days.")],
  };

  it("renders a native disclosure, open when asked", () => {
    expect(html(doc(details))).toMatch(
      /<details[^>]*data-block="details"[^>]*open=""[^>]*><summary>Shipping \*times\*<\/summary><p>Two days.<\/p><\/details>/,
    );
    expect(html(doc({ ...details, attrs: { summary: "S" } }))).not.toContain("open");
  });

  it("exports the summary as a bold line followed by the content", () => {
    expect(md(doc(details))).toBe("**Shipping \\*times\\***\n\nTwo days.");
  });
});

describe("callout", () => {
  const callout: BlockDocument = {
    type: "callout",
    attrs: { tone: "warning", title: "Before *you* start" },
    content: [p("Save your work.")],
  };

  it("renders a note, with its title when it has one", () => {
    expect(html(doc(callout))).toMatch(
      /<div[^>]*data-block="callout"[^>]*data-tone="warning" role="note"><p class="rubrel-callout-title">Before \*you\* start<\/p><p>Save your work.<\/p><\/div>/,
    );
    expect(html(doc({ ...callout, attrs: {} }))).toMatch(/data-tone="note" role="note"><p>Save/);
  });

  it("exports the title as a bold line followed by the content", () => {
    expect(md(doc(callout))).toBe("**Before \\*you\\* start**\n\nSave your work.");
  });
});

describe("spacer", () => {
  it("renders an empty, hidden block with its height token", () => {
    expect(html(doc({ type: "spacer", attrs: { height: "space-9" } }))).toMatch(
      /<div[^>]*data-block="spacer"[^>]*data-height="space-9" aria-hidden="true"><\/div>/,
    );
  });

  it("is dropped from Markdown without leaving blank lines", () => {
    expect(md(doc(p("a"), { type: "spacer" }, p("b")))).toBe("a\n\nb");
  });
});
