import { describe, expect, it } from "vitest";
import { scopeThemeCss } from "./theme-css";

// Spec: ADR 0041 (theme styles scoped under the canvas root, in a cascade layer below the admin's).
describe("scopeThemeCss", () => {
  it("nests every rule under the canvas root, in the rubrel.blocks layer", () => {
    expect(scopeThemeCss(".hero h2 { margin: 0 }")).toBe(
      "@layer rubrel.blocks{.rubrel-canvas{.hero h2{ margin: 0 }}}",
    );
  });

  it("turns the page roots into the canvas itself, in lists and with other selectors untouched", () => {
    const css = scopeThemeCss(
      ":root { --a: 1 } body, .x { color: red } html.dark .y { color: blue } bodyguard { x: 1 }",
    );
    expect(css).toContain("&{ --a: 1 }");
    expect(css).toContain("&,.x{ color: red }");
    expect(css).toContain("&.dark .y{ color: blue }");
    expect(css).toContain("bodyguard{ x: 1 }");
  });

  it("scopes the rules inside media queries and layers", () => {
    expect(scopeThemeCss("@media (min-width: 48rem) { body { gap: 1px } .a { gap: 2px } }")).toBe(
      "@layer rubrel.blocks{.rubrel-canvas{@media (min-width: 48rem){&{ gap: 1px }.a{ gap: 2px }}}}",
    );
  });

  it("keeps what cannot be nested outside the scope", () => {
    const css = scopeThemeCss(
      '@import "x.css"; @font-face { font-family: A; src: url(a.woff2) } @keyframes k { from { opacity: 0 } to { opacity: 1 } } .a { animation: k 1s }',
    );
    expect(css.startsWith('@import "x.css";@font-face{')).toBe(true);
    expect(css).toContain("@keyframes k{");
    expect(css.endsWith("@layer rubrel.blocks{.rubrel-canvas{.a{ animation: k 1s }}}")).toBe(true);
  });

  it("ignores comments, braces and commas inside strings and :is()", () => {
    const css = scopeThemeCss('/* a { b } */ .a:is(.b, .c)::after { content: "}{;," } .d { x: 1 }');
    expect(css).toBe(
      '@layer rubrel.blocks{.rubrel-canvas{.a:is(.b, .c)::after{ content: "}{;," }.d{ x: 1 }}}',
    );
  });
});
