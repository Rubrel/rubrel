import { createElement, Fragment, useContext, type ReactNode } from "react";
import { safeUrl } from "../editor/safe-url";
import type { BlockSchema } from "../editor/schema";
import { KitContext, type Kit, type Node } from "./kit";

// Renders the stored block tree (ADR 0037) to React for the public site, without the editor: plain
// elements for the text nodes and the layout blocks, the theme's components for its blocks. The output
// matches the editor's renderDocument on the shared corpus, except where the corpus says why not.

// Renders a block document. Templates use it for each document they show.
export function Blocks({ doc }: { doc: Node }) {
  const kit = useContext(KitContext);
  if (!kit) throw new Error("Blocks must be rendered by the theme kit");
  return <>{children(kit, doc.content, 0)}</>;
}

const MAX_DEPTH = 64; // as in Go: deeper nodes are left out

function children(kit: Kit, nodes: Node[] | undefined, depth: number): ReactNode[] {
  if (depth > MAX_DEPTH) return [];
  return (nodes ?? []).map((n, i) => <Fragment key={i}>{block(kit, n, depth + 1)}</Fragment>);
}

const TAGS: Record<string, string> = {
  paragraph: "p",
  blockquote: "blockquote",
  bulletList: "ul",
  listItem: "li",
  hardBreak: "br",
  horizontalRule: "hr",
};

function block(kit: Kit, n: Node, depth: number): ReactNode {
  const inner = () => children(kit, n.content, depth);
  if (n.type === "text") return marked(n);
  const tag = TAGS[n.type];
  if (tag) return createElement(tag, null, ...(tag === "br" || tag === "hr" ? [] : inner()));
  const special = SPECIAL[n.type];
  if (special) return special(n, inner());
  return registered(kit, n, inner);
}

const SPECIAL: Record<string, (n: Node, inner: ReactNode[]) => ReactNode> = {
  heading: (n, inner) =>
    createElement(`h${Math.min(Math.max(Number(n.attrs?.level) || 1, 1), 6)}`, null, ...inner),
  orderedList: (n, inner) => {
    const start = Number(n.attrs?.start ?? 1);
    return <ol start={Number.isInteger(start) && start !== 1 ? start : undefined}>{inner}</ol>;
  },
  codeBlock: (n, inner) => {
    const language =
      typeof n.attrs?.language === "string" && n.attrs.language !== "" ? n.attrs.language : undefined;
    return (
      <pre>
        <code className={language && `language-${language}`}>{inner}</code>
      </pre>
    );
  },
};

function registered(kit: Kit, n: Node, inner: () => ReactNode[]): ReactNode {
  const schema = kit.schemas.get(n.type);
  // An unknown type (a block the theme no longer declares) keeps its children, as in Go's Markdown.
  if (!schema) return <>{inner()}</>;
  const attrs = withDefaults(schema, n.attrs);
  const Component = kit.components[n.type];
  if (Component) {
    kit.enter?.(String(n.attrs?.id ?? ""), n.type);
    return <Component attrs={attrs}>{schema["x-rubrel"].content ? inner() : undefined}</Component>;
  }
  return (
    <div
      {...dataAttributes(attrs)}
      data-block={n.type}
      data-label={schema.title}
      className={`rubrel-block rubrel-block-${n.type}`}
    >
      {inner()}
    </div>
  );
}

// The schema's props, in schema order, with their defaults: what the editor's node gives a component.
function withDefaults(
  schema: BlockSchema,
  attrs: Record<string, unknown> | undefined,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    out[key] = attrs?.[key] ?? property.default ?? null;
  }
  return out;
}

function dataAttributes(attrs: Record<string, unknown>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(attrs)) {
    if (value !== null && value !== undefined)
      out[`data-${key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`] = String(value);
  }
  return out;
}

// Marks from outermost to innermost, as the editor nests them.
const MARKS = ["link", "bold", "italic", "strike", "underline", "code"] as const;
const MARK_TAGS: Record<string, string> = {
  bold: "strong",
  italic: "em",
  strike: "s",
  underline: "u",
  code: "code",
};

function marked(n: Node): ReactNode {
  let out: ReactNode = n.text ?? "";
  for (const type of [...MARKS].reverse()) {
    const mark = n.marks?.find((m) => m.type === type);
    if (!mark) continue;
    if (type === "link") {
      // An unsafe link keeps its text and loses the link.
      const href = safeUrl(mark.attrs?.href);
      if (href) out = <a href={href}>{out}</a>;
    } else {
      out = createElement(MARK_TAGS[type] ?? "span", null, out);
    }
  }
  return out;
}
