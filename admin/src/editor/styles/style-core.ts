// Entry of the lazy style chunk (style-core-module.ts): the theme's style file, the resolver of a
// block's classes and the canvas stylesheet, kept out of the editor chunk and of the theme setup chunk.
import { generateCss } from "./css";

export { parseStylesConfig, type StylesConfig } from "./config";
export { generateCss } from "./css";
export { resolveClasses } from "./resolve";

// The sheet that receives the rules of custom values as blocks use them (ADR 0042): one constructed
// stylesheet, filled with insertRule. Returns how to add a rule and what removes the sheet.
export function createCustomSheet(): { add: (css: string) => void; remove: () => void } {
  if (typeof CSSStyleSheet === "undefined" || !("adoptedStyleSheets" in document))
    return { add: () => undefined, remove: () => undefined };
  const sheet = new CSSStyleSheet();
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  return {
    add: (css) => sheet.insertRule(css, sheet.cssRules.length),
    remove: () => {
      document.adoptedStyleSheets = document.adoptedStyleSheets.filter((candidate) => candidate !== sheet);
    },
  };
}

// Puts the theme's stylesheet in the page for the canvas, through the CSSOM (a constructed
// stylesheet: no style element or attribute, which a nonce CSP would block). Its cascade layers keep
// the order of the published page. Returns what removes it.
export function installSheet(css: ReturnType<typeof generateCss>): () => void {
  if (typeof CSSStyleSheet === "undefined" || !("adoptedStyleSheets" in document)) return () => undefined;
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(css);
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  return () => {
    document.adoptedStyleSheets = document.adoptedStyleSheets.filter((candidate) => candidate !== sheet);
  };
}
