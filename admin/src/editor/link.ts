import { Link } from "@tiptap/extension-link";
import { safeUrl } from "./safe-url";

// Absolute web links leave the site: the new page gets no handle on this one and no referrer.
// Relative, anchor and mail links stay plain. Computed when rendering, never stored, so a rel or a
// target pasted from another page cannot reach the front.
export function linkRel(href: string): string | null {
  return /^https?:\/\//i.test(href) ? "noopener noreferrer" : null;
}

// What an editor types in the link field, made into a URL: "example.com" becomes https, an email
// address becomes mailto. Anything that is still not a safe URL is refused (null).
export function linkFromInput(input: string): string | null {
  const text = input.trim();
  if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/.test(text)) return safeUrl(`mailto:${text}`);
  if (/^[\w-]+(\.[\w-]+)+([/?#:]\S*)?$/.test(text)) return safeUrl(`https://${text}`);
  return safeUrl(text);
}

// Markdown link target: the <…> form keeps spaces and parentheses inside the URL.
const markdownTarget = (href: string) =>
  /[\s()<>]/.test(href) ? `<${href.replace(/[<>\s]/g, encodeURIComponent)}>` : href;

// StarterKit's link, held to safeUrl everywhere a URL comes in or goes out: typed, pasted (HTML,
// plain text or Markdown), stored, rendered and exported. An unsafe link keeps its text and loses
// the link. The only attribute is href: target and rel are decided on output.
export const SafeLink = Link.extend({
  addAttributes() {
    return { href: { default: null, parseHTML: (element: HTMLElement) => element.getAttribute("href") } };
  },
  renderHTML({ HTMLAttributes }) {
    const href = safeUrl(HTMLAttributes.href);
    return href ? ["a", { href, rel: linkRel(href) }, 0] : ["span", {}, 0];
  },
  parseMarkdown: (token, helpers) => {
    const content = helpers.parseInline(token.tokens ?? []);
    const href = safeUrl(token.href);
    return href ? helpers.applyMark("link", content, { href }) : content;
  },
  renderMarkdown: (node, helpers) => {
    const text = helpers.renderChildren(node);
    const href = safeUrl(node.attrs?.href);
    return href ? `[${text}](${markdownTarget(href)})` : text;
  },
}).configure({
  openOnClick: false,
  defaultProtocol: "https",
  HTMLAttributes: {},
  isAllowedUri: (url) => safeUrl(url) !== null,
});
