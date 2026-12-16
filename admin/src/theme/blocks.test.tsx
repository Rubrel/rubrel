import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import corpus from "../../../testdata/markdown/corpus.json";
import { registerDemoTheme } from "../demo-theme";
import { demoComponents } from "../demo-theme/components";
import hero from "../../../themes/demo/blocks/hero.schema.json";
import { createBlockRegistry } from "../editor/registry";
import { renderDocument } from "../editor/server";
import type { BlockDocument } from "../editor/types";
import { Blocks } from "./blocks";
import { createKit, KitContext, type Node } from "./kit";

// Spec: ADR-0038, ADR-0039. The public renderer has no editor code (the Node memory budget), so it is
// checked against the editor's renderDocument on the shared corpus: byte for byte, except below.
const registry = createBlockRegistry();
registerDemoTheme(registry);
const kit = createKit([hero], demoComponents);

const DIFFERENCES: Record<string, string> = {
  "every mark":
    "Links on the public site are plain <a href>: no target=_blank (the visitor decides), no blanket nofollow on the site's own links.",
  "link around marks": "Same: plain links.",
  "layout and theme blocks in reading order":
    "The editor writes a block's stored style as data-style, to read it back when HTML is pasted; the public site prints the classes Go resolved from it instead (ADR 0042).",
  "block styles of text blocks are left out":
    "Same on paragraphs and headings: the editor writes data-style; the public site prints resolved classes.",
  "unsafe and unusual links":
    "An unsafe link keeps its text and loses the link, instead of an <a> with an empty href.",
};

const publicHtml = (doc: Node) =>
  renderToStaticMarkup(
    <KitContext.Provider value={kit}>
      <Blocks doc={doc} />
    </KitContext.Provider>,
  );
const editorHtml = (doc: unknown) =>
  renderToStaticMarkup(<>{renderDocument(doc as BlockDocument, registry, demoComponents)}</>);

describe("public renderer against the editor's renderDocument", () => {
  it.each((corpus as { cases: { name: string; doc: Node }[] }).cases.map((c) => [c.name, c] as const))(
    "%s",
    (name, c) => {
      if (DIFFERENCES[name]) expect(publicHtml(c.doc)).not.toBe(editorHtml(c.doc));
      else expect(publicHtml(c.doc)).toBe(editorHtml(c.doc));
    },
  );

  it("never writes an unsafe link", () => {
    const html = publicHtml({
      type: "doc",
      content: [
        {
          type: "paragraph",
          content: [
            { type: "text", text: "x", marks: [{ type: "link", attrs: { href: "javascript:alert(1)" } }] },
          ],
        },
      ],
    });
    expect(html).toBe("<p>x</p>");
  });
});
