import { useContext, type ReactNode } from "react";
import { EditingContext, useBlock } from "./block-context";

// Marks where a prop of the block appears (ADR 0040). On the server and the public site it renders
// the prop as escaped text (a rich prop as its four marks), with the element the theme chose; the editor supplies the editable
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

export function EditableText({ prop, as, className }: EditableTextProps): ReactNode {
  const block = useBlock();
  const editing = useContext(EditingContext);
  if (editing?.inline(prop)) {
    return <editing.Region prop={prop} as={as ?? "span"} className={className} />;
  }
  // What is drawn where nothing is edited comes with the block (block-scope.tsx), so a theme component
  // carries only the marker.
  return block.render(block, prop, as, className);
}
