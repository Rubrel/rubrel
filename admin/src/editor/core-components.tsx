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

const blockAttributes = (node: PMNode) => ({
  "data-block": node.type.name,
  "data-id": typeof node.attrs.id === "string" ? node.attrs.id : undefined,
  className: `rubrel-block rubrel-block-${node.type.name}`,
});

const text = (value: unknown) => (typeof value === "string" ? value.trim() : "");

function Table({ node, renderElement }: MappingProps) {
  const rows: PMNode[][] = [];
  node.forEach((row) => {
    const cells: PMNode[] = [];
    row.forEach((cell) => cells.push(cell));
    rows.push(cells);
  });
  // Rows from the API may be ragged: every row gets as many cells as the widest one.
  const columns = Array.from({ length: Math.max(0, ...rows.map((cells) => cells.length)) }, (_, i) => i);
  const inline = (cell: PMNode | undefined) => {
    const parts: ReactNode[] = [];
    cell?.forEach((child) => parts.push(renderElement({ content: child, parent: cell })));
    return parts;
  };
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

function Details({ node, children }: MappingProps) {
  return (
    <details {...blockAttributes(node)} open={node.attrs.open === true}>
      <summary>{text(node.attrs.summary)}</summary>
      {children}
    </details>
  );
}

function Button({ node, children }: MappingProps) {
  const href = safeUrl(node.attrs.url);
  const newTab = href !== null && node.attrs.newTab === true;
  return (
    <div {...blockAttributes(node)} data-variant={String(node.attrs.variant ?? "primary")}>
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

function Spacer({ node }: MappingProps) {
  return <div {...blockAttributes(node)} data-height={String(node.attrs.height ?? "")} aria-hidden="true" />;
}

// Default node mapping of the static renderer; a theme's components take precedence.
export const coreNodeMapping = { table: Table, details: Details, button: Button, spacer: Spacer };
