import type { Node as PMNode } from "@tiptap/pm/model";
import type { ReactNode } from "react";
import { safeUrl } from "./safe-url";

// Server-side HTML of the core blocks whose meaning needs real elements (ADR 0007): a table, a
// disclosure, a link. The editor shows the same blocks as editable frames instead: a closed
// <details> would hide text being edited, and a live link inside editable text would navigate.
// Server-only: imported by server.tsx, never by the editor chunk.

type MappingProps = {
  node: PMNode;
  children?: ReactNode;
  renderElement: (props: { content: PMNode; parent: PMNode }) => ReactNode;
};

const string = (value: unknown) => (typeof value === "string" ? value : undefined);
const text = (value: unknown) => string(value)?.trim() ?? "";

const blockAttributes = (node: PMNode) => ({
  "data-block": node.type.name,
  "data-id": string(node.attrs.id),
  className: `rubrel-block rubrel-block-${node.type.name}`,
});

export function Table({ node, renderElement }: MappingProps) {
  const rows = node.children.map((row) => row.children);
  // Rows from the API may be ragged: every row gets as many cells as the widest one.
  const columns = Array.from({ length: Math.max(0, ...rows.map((cells) => cells.length)) }, (_, i) => i);
  const inline = (cell: PMNode | undefined) =>
    cell?.children.map((child) => renderElement({ content: child, parent: cell }));
  const header = node.attrs.headerRow !== false && rows.length > 0;
  const [head = [], ...body] = header ? rows : [[], ...rows];
  const caption = text(node.attrs.caption);
  return (
    <table {...blockAttributes(node)}>
      {caption !== "" && <caption>{caption}</caption>}
      {header && (
        <thead>
          <tr>
            {columns.map((i) => (
              <th key={i} scope="col">
                {inline(head[i])}
              </th>
            ))}
          </tr>
        </thead>
      )}
      <tbody>
        {body.map((cells, r) => (
          <tr key={r}>
            {columns.map((i) => (
              <td key={i}>{inline(cells[i])}</td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function Details({ node, children }: MappingProps) {
  return (
    <details {...blockAttributes(node)} open={node.attrs.open === true}>
      <summary>{text(node.attrs.summary)}</summary>
      {children}
    </details>
  );
}

export function Callout({ node, children }: MappingProps) {
  const title = text(node.attrs.title);
  return (
    <div {...blockAttributes(node)} data-tone={string(node.attrs.tone)} role="note">
      {title && <p className="rubrel-callout-title">{title}</p>}
      {children}
    </div>
  );
}

export function Button({ node, children }: MappingProps) {
  const href = safeUrl(node.attrs.url);
  const newTab = href !== null && node.attrs.newTab === true;
  return (
    <div {...blockAttributes(node)} data-variant={string(node.attrs.variant)}>
      {href ? (
        <a
          href={href}
          target={newTab ? "_blank" : undefined}
          rel={newTab ? "noopener noreferrer" : undefined}
        >
          {children}
        </a>
      ) : (
        <span>{children}</span>
      )}
    </div>
  );
}

export function Spacer({ node }: MappingProps) {
  return <div {...blockAttributes(node)} data-height={String(node.attrs.height ?? "")} aria-hidden="true" />;
}
