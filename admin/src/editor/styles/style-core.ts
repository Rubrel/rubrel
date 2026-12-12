// Entry of the lazy style chunk (style-core-module.ts): the theme's style file, the resolver of a
// block's classes and the canvas stylesheet, kept out of the editor chunk and of the theme setup chunk.
import { generateCss } from "./css";

export { parseStylesConfig, type StylesConfig } from "./config";
export { generateCss } from "./css";
export { resolveClasses } from "./resolve";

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
