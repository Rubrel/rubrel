import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { registerDemoTheme } from "../demo-theme";
import { demoComponents } from "../demo-theme/components";
import { createBlockRegistry } from "../editor/registry";
import { hasInlineProps, parseBlockSchema } from "../editor/schema";
import { defaultProps } from "../editor/schema";
import { BlockScope } from "./block-scope";
import { EditingContext, type BlockProps, type Editing } from ".";

// Spec: ADR-0040 ("a test renders each block in a probing context and fails if an inline prop has no
// region, or has two"; "a block whose schema has inline props must have a component").
const registry = createBlockRegistry();
registerDemoTheme(registry);

// The regions a component asks for, with every prop filled in (an empty optional prop may render none).
function regionsOf(name: string, Component: (props: BlockProps) => React.ReactNode): string[] {
  const schema = registry.get(name);
  if (!schema) throw new Error(`no schema for ${name}`);
  const attrs = Object.fromEntries(
    Object.entries(defaultProps(schema)).map(([key, value]) => [
      key,
      value ?? (schema.properties?.[key]?.type === "string" ? "text" : value),
    ]),
  );
  const seen: string[] = [];
  const editing: Editing = {
    inline: (prop) => schema.properties?.[prop]?.["x-rubrel-inline"] !== undefined,
    Region: ({ prop }) => {
      seen.push(prop);
      return null;
    },
  };
  renderToStaticMarkup(
    <EditingContext.Provider value={editing}>
      <BlockScope attrs={attrs} schema={schema}>
        <Component attrs={attrs} />
      </BlockScope>
    </EditingContext.Provider>,
  );
  return seen;
}

describe("theme blocks with props typed in place", () => {
  const withInline = registry.list().filter(hasInlineProps);

  it("finds the demo hero", () => {
    expect(withInline.map((schema) => schema["x-rubrel"].name)).toContain("hero");
  });

  it.each(withInline.map((schema) => [schema["x-rubrel"].name, schema] as const))(
    "%s has a component, and exactly one region for each inline prop",
    (name, schema) => {
      const Component = (demoComponents as Record<string, (props: BlockProps) => React.ReactNode>)[name];
      expect(Component, `${name} has no component`).toBeDefined();
      const inline = Object.entries(schema.properties ?? {})
        .filter(([, property]) => property["x-rubrel-inline"] !== undefined)
        .map(([key]) => key)
        .sort();
      expect(regionsOf(name, Component as (props: BlockProps) => React.ReactNode).sort()).toEqual(inline);
    },
  );
});

describe("x-rubrel-inline in the block schema", () => {
  const prop = (property: object) => ({
    $id: "urn:test:x",
    title: "X",
    type: "object",
    additionalProperties: false,
    properties: { a: { type: "string", ...property } },
    "x-rubrel": { name: "x", category: "theme" },
  });

  it("accepts a plain string marked text", () => {
    expect(parseBlockSchema(prop({ "x-rubrel-inline": "text", maxLength: 10 }))).toBeDefined();
  });

  it.each([
    ["an unknown kind", { "x-rubrel-inline": "html" }, "unknown x-rubrel-inline"],
    ["a boolean", { "x-rubrel-inline": true }, "unknown x-rubrel-inline"],
    ["an enum", { "x-rubrel-inline": "text", enum: ["a"] }, "no enum"],
    ["a link", { "x-rubrel-inline": "text", format: "uri" }, "no enum, format, token or widget"],
    [
      "a textarea widget",
      { "x-rubrel-inline": "text", "x-rubrel-widget": "textarea" },
      "format, token or widget",
    ],
  ])("rejects %s", (_name, property, message) => {
    expect(() => parseBlockSchema(prop(property))).toThrow(message);
  });

  it("rejects it on a prop that is not a string", () => {
    const raw = prop({ "x-rubrel-inline": "text" });
    raw.properties.a.type = "number";
    expect(() => parseBlockSchema(raw)).toThrow("takes a text");
  });
});
