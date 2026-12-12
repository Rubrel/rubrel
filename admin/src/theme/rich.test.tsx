import { readFileSync } from "node:fs";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { richMarkdown } from "../editor/rich-markdown";
import { safeUrl } from "../editor/safe-url";
import { readRich, richPlainText } from "./rich";
import { renderRich } from "./rich-render";

// Spec: ADR-0040, ADR-0022. The corpus is shared with core/richtext (Go).
type Case = { name: string; value: unknown; plain: string; markdown: string; normalized: unknown };
const corpus = JSON.parse(
  readFileSync(new URL("../../../core/richtext/testdata/corpus.json", import.meta.url), "utf8"),
) as { cases: Case[]; urls: [string, boolean][] };

describe("rich text, on the corpus shared with Go", () => {
  it.each(corpus.cases)("$name", ({ value, plain, markdown, normalized }) => {
    expect(readRich(value)).toStrictEqual(normalized);
    expect(richPlainText(value)).toBe(plain);
    expect(richMarkdown(value)).toBe(markdown);
  });

  it.each(corpus.urls)("safeUrl(%j) is %s", (url, safe) => {
    expect(safeUrl(url) !== null).toBe(safe);
  });
});

describe("renderRich", () => {
  const html = (value: unknown) => renderToStaticMarkup(<>{renderRich(value)}</>);

  it("draws the four marks as elements and escapes the text", () => {
    expect(
      html([
        { type: "text", text: "<b>", marks: [{ type: "bold" }] },
        { type: "text", text: "i", marks: [{ type: "italic" }] },
        { type: "text", text: "c", marks: [{ type: "code" }] },
        { type: "text", text: "l", marks: [{ type: "link", attrs: { href: "https://example.test/" } }] },
      ]),
    ).toBe(
      "<strong>&lt;b&gt;</strong><em>i</em><code>c</code>" +
        '<a href="https://example.test/" rel="noopener noreferrer">l</a>',
    );
  });

  it("keeps the text of an unsafe link or unknown mark, and ignores what is not text", () => {
    const bad = { type: "link", attrs: { href: "javascript:alert(1)" } };
    expect(html([{ type: "text", text: "x", marks: [bad, { type: "u" }] }, null, { type: "image" }])).toBe(
      "x",
    );
    expect(html("a string")).toBe("");
  });
});
