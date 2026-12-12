import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { registerDemoTheme } from "../demo-theme";
import { demoComponents } from "../demo-theme/components";
import { createBlockRegistry } from "../editor/registry";
import { renderDocument } from "../editor/server";
import type { BlockSchema } from "../editor/schema";
import { BlockScope } from "./block-scope";
import { EditableText, EditingContext, type Editing } from ".";

// Spec: docs/specs/Rendering.md milestone 1 and ADR 0040 (the static EditableText); ADR 0007.
const schema = {
  $id: "urn:test",
  title: "Test",
  type: "object",
  properties: { title: { type: "string" }, note: { type: "string" } },
  required: ["title"],
  additionalProperties: false,
  "x-rubrel": { name: "test", category: "theme" },
} satisfies BlockSchema;

const html = (attrs: Record<string, unknown>, tree: React.ReactNode, editing?: Editing) =>
  renderToStaticMarkup(
    <EditingContext.Provider value={editing ?? null}>
      <BlockScope attrs={attrs} schema={schema}>
        {tree}
      </BlockScope>
    </EditingContext.Provider>,
  );

describe("EditableText (static)", () => {
  it("renders the prop as escaped text in the chosen element", () => {
    expect(html({ title: "a <b> & c" }, <EditableText prop="title" as="h2" className="x" />)).toBe(
      '<h2 class="x">a &lt;b&gt; &amp; c</h2>',
    );
  });

  it("renders bare text without an element", () => {
    expect(html({ title: "plain" }, <EditableText prop="title" />)).toBe("plain");
  });

  it("renders nothing for an empty optional prop, an empty element for a required one", () => {
    expect(html({ title: "t", note: "" }, <EditableText prop="note" as="p" />)).toBe("");
    expect(html({ title: "t" }, <EditableText prop="note" as="p" />)).toBe("");
    expect(html({ title: "" }, <EditableText prop="title" as="h2" />)).toBe("<h2></h2>");
    expect(html({ title: null }, <EditableText prop="title" as="h2" />)).toBe("<h2></h2>");
  });

  it("fails clearly outside a block", () => {
    expect(() => renderToStaticMarkup(<EditableText prop="title" />)).toThrow(/no block context/);
  });

  it("hands inline props to the editor's region, and leaves the other props static", () => {
    const editing: Editing = {
      inline: (prop) => prop === "title",
      Region: ({ prop, as }) => <i data-region={`${prop}:${as}`} />,
    };
    const tree = (
      <>
        <EditableText prop="title" as="h2" />
        <EditableText prop="title" />
        <EditableText prop="note" as="p" />
      </>
    );
    expect(html({ title: "T", note: "N" }, tree, editing)).toBe(
      '<i data-region="title:h2"></i><i data-region="title:span"></i><p>N</p>',
    );
  });
});

describe("the demo hero written with EditableText", () => {
  const registry = createBlockRegistry();
  registerDemoTheme(registry);
  const render = (attrs: Record<string, unknown>) =>
    renderToStaticMarkup(
      <>{renderDocument({ type: "doc", content: [{ type: "hero", attrs }] }, registry, demoComponents)}</>,
    );

  // The expected strings are the output of the hero before it used the kit: nothing changes for
  // visitors (milestone 1: "renderDocument output is identical").
  it.each([
    [
      {
        headline: "Build",
        intro: [{ type: "text", text: "Raw & <local>" }],
        ctaLabel: "Visit",
        ctaUrl: "https://example.test/",
        variant: "ink",
        fullWidth: true,
      },
      '<section class="hero" data-variant="ink" data-full-width="true"><h2>Build</h2><p>Raw &amp; &lt;local&gt;</p><a href="https://example.test/">Visit</a></section>',
    ],
    [
      { headline: "Only a headline" },
      '<section class="hero" data-full-width="false"><h2>Only a headline</h2></section>',
    ],
    [
      { headline: "", intro: [], ctaLabel: "Label without link", ctaUrl: "" },
      '<section class="hero" data-full-width="false"><h2></h2></section>',
    ],
    [
      { headline: "x", ctaLabel: "Click", ctaUrl: "javascript:alert(1)" },
      '<section class="hero" data-full-width="false"><h2>x</h2></section>',
    ],
    [
      { headline: "x", ctaLabel: "", ctaUrl: "/go" },
      '<section class="hero" data-full-width="false"><h2>x</h2></section>',
    ],
  ])("renders %j as before", (attrs, expected) => {
    expect(render(attrs)).toBe(expected);
  });
});
