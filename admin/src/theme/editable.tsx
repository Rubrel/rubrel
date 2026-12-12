import { createElement, useContext, type ReactNode } from "react";
import { BlockContext, EditingContext, useBlock, type BlockContextValue } from "./block-context";

// Marks where a prop of the block appears (ADR 0040). On the server and the public site it renders
// the prop as escaped text, with the element the theme chose; the editor supplies the editable
// version (a labelled textbox) through EditingContext, from its lazy chunk. Without `as`, the static
// output is the bare text, and the editor wraps it in a span.

export type EditableTag =
  | "h1"
  | "h2"
  | "h3"
  | "h4"
  | "h5"
  | "h6"
  | "p"
  | "span"
  | "div"
  | "strong"
  | "em"
  | "small"
  | "blockquote"
  | "figcaption"
  | "li"
  | "label";

export type EditableTextProps = { prop: string; as?: EditableTag; className?: string };

// A prop that is not required and is empty renders nothing, so the page has no empty element.
function staticText(block: BlockContextValue, prop: string): string | null {
  const value = block.attrs[prop];
  const required = block.schema?.required?.includes(prop) === true;
  if (typeof value !== "string") return required ? "" : null;
  return value === "" && !required ? null : value;
}

export function EditableText({ prop, as, className }: EditableTextProps): ReactNode {
  const block = useBlock();
  const editing = useContext(EditingContext);
  if (editing?.inline(prop)) {
    return <editing.Region prop={prop} as={as ?? "span"} className={className} />;
  }
  const text = staticText(block, prop);
  if (text === null) return null;
  return as ? createElement(as, { className }, text) : text;
}

// Gives a component the block it renders: used by the renderers around every theme component.
export function BlockScope(props: BlockContextValue & { children: ReactNode }) {
  const { children, ...block } = props;
  return <BlockContext.Provider value={block}>{children}</BlockContext.Provider>;
}
