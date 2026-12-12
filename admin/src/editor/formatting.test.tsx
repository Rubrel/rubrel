import { MarkdownManager } from "@tiptap/markdown";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { coreExtensions } from "./extensions";
import { TextSelection } from "@tiptap/pm/state";
import { blockLink, linkAtCaret } from "./formatting";
import { linkFromInput, linkRel } from "./link";
import { createBlockRegistry } from "./registry";
import { renderDocument, toMarkdown } from "./server";
import { cursorIn, docOf, node, p } from "./test-state";
import type { BlockDocument } from "./types";

// Spec: ADR-0037 (inline formatting, lot B of docs/specs/Editor-Gutenberg-parity.md): every mark
// and alignment renders on the server and exports to Markdown; unsafe links never render.
const registry = createBlockRegistry();
type Mark = { type: string; attrs?: Record<string, unknown> };
const text = (value: string, ...marks: Mark[]) => ({ type: "text", text: value, marks });
const link = (href: string) => ({ type: "link", attrs: { href } });
const doc = (...content: BlockDocument[]): BlockDocument => ({ type: "doc", content });
const paragraph = (...content: BlockDocument[]): BlockDocument => ({ type: "paragraph", content });
const html = (document: BlockDocument) => renderToString(<>{renderDocument(document, registry)}</>);

const marked = doc(
  paragraph(
    text("bold", { type: "bold" }),
    text(" "),
    text("italic", { type: "italic" }),
    text(" "),
    text("struck", { type: "strike" }),
    text(" "),
    text("code", { type: "code" }),
    text(" "),
    text("under", { type: "underline" }),
    text(" "),
    text("site", link("https://example.test/a"), { type: "bold" }),
    text(" "),
    text("page", link("/about")),
  ),
);

describe("marks", () => {
  it("render on the server", () => {
    const out = html(marked);
    expect(out).toContain("<strong>bold</strong>");
    expect(out).toContain("<em>italic</em>");
    expect(out).toContain("<s>struck</s>");
    expect(out).toContain("<code>code</code>");
    expect(out).toContain("<u>under</u>");
    expect(out).toContain(
      '<a href="https://example.test/a" rel="noopener noreferrer"><strong>site</strong></a>',
    );
    expect(out).toContain('<a href="/about">page</a>');
    expect(out).not.toContain("target=");
  });

  it("export to Markdown and come back", () => {
    const markdown = toMarkdown(marked, registry);
    expect(markdown).toBe(
      "**bold** *italic* ~~struck~~ `code` <u>under</u> [**site**](https://example.test/a) [page](/about)",
    );
    const manager = new MarkdownManager({ extensions: coreExtensions(registry) });
    expect(manager.serialize(manager.parse(markdown)).trim()).toBe(markdown);
  });

  it("keep a URL with spaces or parentheses in one Markdown link", () => {
    const markdown = toMarkdown(doc(paragraph(text("wiki", link("https://w.test/a_(b) c")))), registry);
    expect(markdown).toBe("[wiki](<https://w.test/a_(b)%20c>)");
  });
});

describe("unsafe links", () => {
  const unsafe = ["javascript:alert(1)", "data:text/html,x", "//evil.test", "vbscript:x"];

  it.each(unsafe)("never render %j", (href) => {
    const out = html(doc(paragraph(text("click", link(href)))));
    expect(out).not.toContain("<a");
    expect(out).not.toContain(href);
    expect(out).toContain("click");
  });

  it.each(unsafe)("are exported as plain text: %j", (href) => {
    expect(toMarkdown(doc(paragraph(text("click", link(href)))), registry)).toBe("click");
  });

  it("are dropped when Markdown is parsed, text kept", () => {
    const manager = new MarkdownManager({ extensions: coreExtensions(registry) });
    const parsed = manager.parse("[click](javascript:alert(1)) and [ok](https://ok.test)");
    expect(JSON.stringify(parsed)).not.toContain("javascript");
    expect(manager.serialize(parsed).trim()).toBe("click and [ok](https://ok.test)");
  });

  it("never come from inline HTML in Markdown", () => {
    // Without a DOM the HTML stays text; in the browser, the link's HTML rule refuses it (e2e).
    const manager = new MarkdownManager({ extensions: coreExtensions(registry) });
    const parsed = manager.parse('x <a href="javascript:alert(1)">y</a> **b**');
    expect(JSON.stringify(parsed)).not.toContain('"link"');
  });

  it("ignore a stored target, rel or class", () => {
    const stored = { type: "link", attrs: { href: "/x", target: "_blank", rel: "opener", class: "evil" } };
    expect(html(doc(paragraph(text("x", stored))))).toContain('<a href="/x">x</a>');
  });
});

describe("text alignment", () => {
  const aligned = doc(
    { type: "paragraph", attrs: { textAlign: "center" }, content: [text("Centered")] },
    { type: "heading", attrs: { level: 2, textAlign: "right" }, content: [text("Right")] },
    { type: "paragraph", attrs: { textAlign: "justify" }, content: [text("Unknown")] },
  );

  it("renders as data-align, never as an inline style", () => {
    const out = html(aligned);
    expect(out).toMatch(/<p[^>]*data-align="center"[^>]*>Centered<\/p>/);
    expect(out).toMatch(/<h2[^>]*data-align="right"[^>]*>Right<\/h2>/);
    expect(out).not.toContain('data-align="justify"');
    expect(out).not.toContain("style=");
  });

  it("is presentation, dropped from Markdown", () => {
    expect(toMarkdown(aligned, registry)).toBe("Centered\n\n## Right\n\nUnknown");
  });
});

describe("linkFromInput", () => {
  it.each([
    ["https://a.test/x", "https://a.test/x"],
    ["  example.com ", "https://example.com"],
    ["example.com/path?q=1", "https://example.com/path?q=1"],
    ["someone@example.com", "mailto:someone@example.com"],
    ["/about", "/about"],
    ["#top", "#top"],
    ["mailto:a@b.test", "mailto:a@b.test"],
  ])("turns %j into %j", (input, url) => expect(linkFromInput(input)).toBe(url));

  it.each(["javascript:alert(1)", "data:text/html,x", "//evil.test", "not a url", ""])(
    "refuses %j",
    (input) => expect(linkFromInput(input)).toBeNull(),
  );
});

describe("linkRel", () => {
  it("protects absolute web links only", () => {
    expect(linkRel("https://a.test")).toBe("noopener noreferrer");
    expect(linkRel("HTTP://a.test")).toBe("noopener noreferrer");
    expect(linkRel("/about")).toBeNull();
    expect(linkRel("#top")).toBeNull();
    expect(linkRel("mailto:a@b.test")).toBeNull();
  });
});

// Spec: ADR-0037, parity review C20: a button is a link itself; the link popover edits its address.
describe("blockLink", () => {
  it("finds the link prop of a button from its schema, and none in a paragraph", () => {
    const button = { ...node("button", [{ type: "text", text: "Go" }]), attrs: { url: "/go" } };
    const state = cursorIn(docOf(node("buttons", [button]), p("Text")), "Go");
    expect(blockLink(state, registry)).toEqual({ pos: 1, key: "url", href: "/go" });
    expect(blockLink(cursorIn(state.doc, "Text"), registry)).toBeNull();
  });
});

// Spec: ADR-0037, parity review C5: the link preview shows for a caret inside a link, not at its end,
// where typing goes on after the link.
describe("linkAtCaret", () => {
  const linked = docOf({
    type: "paragraph",
    content: [
      { type: "text", text: "See " },
      { type: "text", text: "this", marks: [{ type: "link", attrs: { href: "https://example.com" } }] },
    ],
  });
  const at = (pos: number) => {
    const state = cursorIn(linked, "See this");
    return state.apply(state.tr.setSelection(TextSelection.create(linked, pos)));
  };
  it("is the address inside the link and at its start, none at its end or before it", () => {
    expect(linkAtCaret(at(5))).toBe("https://example.com");
    expect(linkAtCaret(at(7))).toBe("https://example.com");
    expect(linkAtCaret(at(9))).toBeNull();
    expect(linkAtCaret(at(3))).toBeNull();
    expect(linkAtCaret(at(7).apply(at(7).tr.setSelection(TextSelection.create(linked, 6, 8))))).toBeNull();
  });
});
