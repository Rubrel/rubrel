// The theme's component stylesheet, made safe for the canvas (ADR 0041): every rule is scoped under
// the canvas root by CSS nesting and the whole sheet sits in the `rubrel.blocks` cascade layer, the
// lowest of the editor's (editor.css), so the admin's styles win where they apply and the theme's
// never leak out of the canvas. The site gets the same file unchanged.

export const CANVAS_ROOT = ".rubrel-canvas";

// At-rules that cannot be nested: they stay at the top, outside the scope.
const HOISTED = /^@(?:-\w+-)?(?:font-face|keyframes|property|import|charset|namespace)\b/i;
// Containers whose rules are scoped like the top level ones.
const CONTAINERS = /^@(?:media|supports|container|layer)\b/i;
// The page's own roots stand for the canvas: a theme styles `body` or `:root` for its whole page.
const ROOT_SELECTOR = /^(?::root|html|body)(?![\w-])/i;

type Statement = { prelude: string; body: string | null };

// Splits CSS into statements at its top level: `prelude { body }` or `prelude ;`.
function statements(css: string): Statement[] {
  const out: Statement[] = [];
  let depth = 0;
  let start = 0;
  let open = -1;
  let quote = "";
  for (let i = 0; i < css.length; i++) {
    const c = css[i];
    if (quote) {
      if (c === "\\") i++;
      else if (c === quote) quote = "";
    } else if (c === '"' || c === "'") quote = c;
    else if (c === "{") {
      if (depth++ === 0) open = i;
    } else if (c === "}" && depth > 0 && --depth === 0) {
      out.push({ prelude: css.slice(start, open).trim(), body: css.slice(open + 1, i) });
      start = i + 1;
    } else if (c === ";" && depth === 0) {
      out.push({ prelude: css.slice(start, i).trim(), body: null });
      start = i + 1;
    }
  }
  return out;
}

const withoutComments = (css: string) => css.replace(/\/\*[\s\S]*?\*\//g, "");

// Splits a selector list at its top-level commas (not those of :is(a, b)).
function selectors(list: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let start = 0;
  for (let i = 0; i < list.length; i++) {
    if (list[i] === "(" || list[i] === "[") depth++;
    else if (list[i] === ")" || list[i] === "]") depth--;
    else if (list[i] === "," && depth === 0) {
      parts.push(list.slice(start, i));
      start = i + 1;
    }
  }
  parts.push(list.slice(start));
  return parts.map((part) => part.trim()).filter(Boolean);
}

function scope(css: string, hoisted: string[]): string {
  return statements(css)
    .map(({ prelude, body }) => {
      if (HOISTED.test(prelude)) {
        hoisted.push(body === null ? `${prelude};` : `${prelude}{${body}}`);
        return "";
      }
      if (body === null) return `${prelude};`;
      if (CONTAINERS.test(prelude)) return `${prelude}{${scope(body, hoisted)}}`;
      if (prelude.startsWith("@")) return `${prelude}{${body}}`;
      return `${selectors(prelude)
        .map((selector) => selector.replace(ROOT_SELECTOR, "&"))
        .join(",")}{${body}}`;
    })
    .join("");
}

export function scopeThemeCss(css: string): string {
  const hoisted: string[] = [];
  const rules = scope(withoutComments(css), hoisted);
  return `${hoisted.join("")}@layer rubrel.blocks{${CANVAS_ROOT}{${rules}}}`;
}

// Adds the scoped stylesheet to the page; returns the function that removes it.
export function installThemeCss(css: string): () => void {
  const style = document.createElement("style");
  style.dataset.rubrelTheme = "";
  style.textContent = scopeThemeCss(css);
  document.head.append(style);
  return () => style.remove();
}
