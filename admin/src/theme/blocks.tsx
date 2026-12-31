import { createElement, Fragment, useContext, type ReactNode } from "react";
import type { BlockSchema } from "../editor/schema";
import { BlockScope } from "./block-scope";
import { KitContext, type Kit, type Node } from "./kit";
import { readRich } from "./rich";
import { safeUrl } from "./safe-url";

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
  if (tag) {
    const props = tag === "p" ? aligned(n) : styled(n);
    return createElement(tag, props, ...(tag === "br" || tag === "hr" ? [] : inner()));
  }
  const special = SPECIAL[n.type];
  if (special) return special(n, inner());
  // A theme's own component for a core block takes precedence, as in the editor's renderDocument.
  const core = kit.components[n.type] ? undefined : CORE[n.type];
  if (core) return core(n, inner, (cell) => children(kit, cell.content, depth + 1));
  return registered(kit, n, inner);
}

// The core blocks whose meaning needs real elements: the same HTML as the editor's server components
// (editor/core-components.tsx), which the corpus compares byte for byte.
const blockAttributes = (n: Node) => ({
  "data-block": n.type,
  "data-id": typeof n.attrs?.id === "string" ? n.attrs.id : undefined,
  className: classNames(`rubrel-block rubrel-block-${n.type}`, n.classes),
  id: n.id,
});

// The classes and the HTML id Go resolved for a block (ADR 0042), as element props.
const styled = (n: Node) => ({
  className: classNames("", n.classes) || undefined,
  id: n.id,
});

// A paragraph's or a heading's text alignment, printed as the editor does (data-align) for the
// theme's stylesheet: never a style attribute, which the page's CSP would block.
const aligned = (n: Node) => {
  const align = n.attrs?.textAlign;
  const known = align === "left" || align === "center" || align === "right";
  return { ...styled(n), "data-align": known ? align : undefined };
};

// The classes an element carries: its own, then the block's resolved ones, each once (Go's marker
// class of a block may be one the element already has).
const classNames = (own: string, resolved: string[] | undefined): string =>
  [
    ...new Set([own, ...(resolved ?? [])].flatMap((names) => names.split(" ")).filter((name) => name !== "")),
  ].join(" ");

const trimmed = (value: unknown) => (typeof value === "string" ? value.trim() : "");

type CoreBlock = (n: Node, inner: () => ReactNode[], cell: (cell: Node) => ReactNode[]) => ReactNode;

const CORE: Record<string, CoreBlock> = {
  table: (n, _inner, cell) => {
    const rows = (n.content ?? []).map((row) => row.content ?? []);
    // Rows from the API may be ragged: every row gets as many cells as the widest one.
    const columns = Array.from({ length: Math.max(0, ...rows.map((cells) => cells.length)) }, (_, i) => i);
    const header = n.attrs?.headerRow !== false && rows.length > 0;
    const [head = [], ...body] = header ? rows : [[], ...rows];
    const caption = trimmed(n.attrs?.caption);
    const content = (node: Node | undefined) => (node ? cell(node) : []);
    return (
      <table {...blockAttributes(n)}>
        {caption !== "" && <caption>{caption}</caption>}
        {header && (
          <thead>
            <tr>
              {columns.map((i) => (
                <th key={i} scope="col">
                  {content(head[i])}
                </th>
              ))}
            </tr>
          </thead>
        )}
        <tbody>
          {body.map((cells, r) => (
            <tr key={r}>
              {columns.map((i) => (
                <td key={i}>{content(cells[i])}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    );
  },
  details: (n, inner) => (
    <details {...blockAttributes(n)} open={n.attrs?.open === true}>
      <summary>{trimmed(n.attrs?.summary)}</summary>
      {inner()}
    </details>
  ),
  callout: (n, inner) => {
    const title = trimmed(n.attrs?.title);
    return (
      <div
        {...blockAttributes(n)}
        data-tone={typeof n.attrs?.tone === "string" ? n.attrs.tone : "note"}
        role="note"
      >
        {title !== "" && <p className="rubrel-callout-title">{title}</p>}
        {inner()}
      </div>
    );
  },
  button: (n, inner) => {
    const href = safeUrl(n.attrs?.url);
    const newTab = href !== null && n.attrs?.newTab === true;
    return (
      <div
        {...blockAttributes(n)}
        data-variant={typeof n.attrs?.variant === "string" ? n.attrs.variant : undefined}
      >
        {href ? (
          <a
            href={href}
            target={newTab ? "_blank" : undefined}
            rel={newTab ? "noopener noreferrer" : undefined}
          >
            {inner()}
          </a>
        ) : (
          <span>{inner()}</span>
        )}
      </div>
    );
  },
  spacer: (n) => (
    <div {...blockAttributes(n)} data-height={String(n.attrs?.height ?? "")} aria-hidden="true" />
  ),
  // Image and file show what Go's view builder resolved (ADR 0049); without a file they print nothing.
  image: (n) => {
    const media = n.media;
    if (!media) return null;
    const alt = n.attrs?.decorative === true ? "" : trimmed(n.attrs?.alt) || (media.alt ?? "");
    const caption = trimmed(n.attrs?.caption);
    const image = (
      <img
        src={media.src}
        srcSet={media.srcset}
        sizes={media.srcset && media.sizes}
        width={media.width}
        height={media.height}
        alt={alt}
        loading="lazy"
        decoding="async"
      />
    );
    return (
      <figure {...blockAttributes(n)}>
        {media.sources ? (
          <picture>
            {media.sources.map((source) => (
              <source key={source.type} type={source.type} srcSet={source.srcset} sizes={media.sizes} />
            ))}
            {image}
          </picture>
        ) : (
          image
        )}
        {caption !== "" && <figcaption>{caption}</figcaption>}
      </figure>
    );
  },
  file: (n) =>
    n.media && (
      <div {...blockAttributes(n)}>
        <a href={n.media.src} download>
          {trimmed(n.attrs?.label) || n.media.filename}
        </a>
        {n.media.detail && <span>{n.media.detail}</span>}
      </div>
    ),
  // A video of another site: a link, and the place of a player that Go's script starts on a click (ADR 0102).
  embed: (n) =>
    n.embed && (
      <figure {...blockAttributes(n)} data-ratio={ratioOf(n)}>
        {n.embed.player && (
          <div className="rubrel-embed-player" data-rubrel-player={n.embed.player} hidden>
            {n.embed.image && <img src={n.embed.image} alt="" loading="lazy" decoding="async" />}
            <button type="button">
              <span>{n.embed.title}</span>
            </button>
          </div>
        )}
        <figcaption>
          <a href={n.embed.page} rel="noopener noreferrer">
            {n.embed.label}
          </a>
        </figcaption>
      </figure>
    ),
  gallery: (n, inner) => <div {...blockAttributes(n)}>{inner()}</div>,
  // The players are the browser's own, with their controls; nothing starts by itself (ADR 0102).
  video: (n) => {
    const media = n.media;
    if (!media) return null;
    return (
      <figure {...blockAttributes(n)} data-ratio={ratioOf(n)}>
        <video
          src={media.src}
          controls
          playsInline
          poster={media.poster}
          preload={media.poster ? "none" : "metadata"}
          crossOrigin={media.captions ? "anonymous" : undefined}
          aria-label={playerName(n)}
        >
          {media.captions && <track kind="captions" src={media.captions} srcLang={media.lang} default />}
        </video>
        {captionOf(n)}
      </figure>
    );
  },
  audio: (n) =>
    n.media && (
      <figure {...blockAttributes(n)}>
        <audio src={n.media.src} controls preload="metadata" aria-label={playerName(n)} />
        {captionOf(n)}
      </figure>
    ),
};

const ratioOf = (n: Node) => (typeof n.attrs?.ratio === "string" ? n.attrs.ratio : "wide");

const playerName = (n: Node) =>
  trimmed(n.attrs?.label) || trimmed(n.attrs?.caption) || (n.media?.filename ?? "");

const captionOf = (n: Node) => {
  const caption = trimmed(n.attrs?.caption);
  return caption !== "" && <figcaption>{caption}</figcaption>;
};

const SPECIAL: Record<string, (n: Node, inner: ReactNode[]) => ReactNode> = {
  heading: (n, inner) =>
    createElement(`h${Math.min(Math.max(Number(n.attrs?.level) || 1, 1), 6)}`, aligned(n), ...inner),
  orderedList: (n, inner) => {
    const start = Number(n.attrs?.start ?? 1);
    return (
      <ol {...styled(n)} start={Number.isInteger(start) && start !== 1 ? start : undefined}>
        {inner}
      </ol>
    );
  },
  codeBlock: (n, inner) => {
    const language =
      typeof n.attrs?.language === "string" && n.attrs.language !== "" ? n.attrs.language : undefined;
    return (
      <pre {...styled(n)}>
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
    // The block style is stored beside the schema's props (ADR 0042): a component may read it.
    const own = typeof n.attrs?.variant === "string" ? { ...attrs, variant: n.attrs.variant } : attrs;
    return (
      <BlockScope attrs={own} schema={schema}>
        <Component attrs={own} className={classNames("", n.classes) || undefined} id={n.id}>
          {schema["x-rubrel"].content ? inner() : undefined}
        </Component>
      </BlockScope>
    );
  }
  return (
    <div
      {...dataAttributes(attrs)}
      data-block={n.type}
      data-label={schema.title}
      className={classNames(`rubrel-block rubrel-block-${n.type}`, n.classes)}
      id={n.id}
    >
      {inner()}
    </div>
  );
}

// The schema's props, in schema order, with their defaults: what the editor's node gives a component.
// Rich text is read into its one stored form, as core/richtext reads it for the templ engine.
function withDefaults(
  schema: BlockSchema,
  attrs: Record<string, unknown> | undefined,
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [key, property] of Object.entries(schema.properties ?? {})) {
    const value = attrs?.[key] ?? property.default ?? null;
    out[key] = property["x-rubrel-inline"] === "rich" ? readRich(value) : value;
  }
  return out;
}

function dataAttributes(attrs: Record<string, unknown>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(attrs)) {
    // A list (rich text) is content, not a setting: it has no data attribute.
    if (value !== null && value !== undefined && typeof value !== "object")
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
