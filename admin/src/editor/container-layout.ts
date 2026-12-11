import { Fragment, type Node as PMNode } from "@tiptap/pm/model";
import { NodeSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import type { BlockRegistry } from "./registry";
import type { BlockLayout, BlockSchema } from "./schema";
import { defaultProps } from "./schema";

export type ChildBounds = { type: string; min: number; max: number };

// A container whose number of children editors can choose (columns: 2 to 4).
export function childBounds(schema: BlockSchema): ChildBounds | null {
  const content = schema["x-rubrel"].content;
  if (typeof content !== "object" || content.only.length !== 1 || content.max === undefined) return null;
  const type = content.only[0];
  if (type === undefined) return null;
  return { type, min: content.min ?? 1, max: content.max };
}

function newChild(state: EditorState, registry: BlockRegistry, type: string): PMNode {
  const schema = registry.get(type);
  const nodeType = state.schema.nodes[type];
  const child = nodeType?.createAndFill(schema ? defaultProps(schema) : null);
  if (!child) throw new Error(`cannot create a "${type}" block`);
  return child;
}

// Sets the number of children of the container at `pos` in one step (one undo). New children are
// empty; removed children hand their content to the last child kept, so nothing is lost. Every
// child's props go back to their defaults, unless `props` gives them (a layout).
export function setChildren(
  state: EditorState,
  registry: BlockRegistry,
  pos: number,
  props: Record<string, unknown>[],
): Transaction | null {
  const container = state.doc.nodeAt(pos);
  const schema = container ? registry.get(container.type.name) : undefined;
  const bounds = schema ? childBounds(schema) : null;
  if (!container || !bounds || props.length < bounds.min || props.length > bounds.max) return null;

  const childSchema = registry.get(bounds.type);
  const defaults = childSchema ? defaultProps(childSchema) : {};
  const children: PMNode[] = [];
  container.forEach((child, _offset, index) => {
    if (index < props.length) {
      children.push(child);
    } else {
      const last = children.length - 1;
      const kept = children[last];
      if (kept) children[last] = kept.copy(kept.content.append(child.content));
    }
  });
  while (children.length < props.length) children.push(newChild(state, registry, bounds.type));
  const updated = children.map((child, index) =>
    child.type.create({ ...child.attrs, ...defaults, ...props[index] }, child.content, child.marks),
  );
  const tr = state.tr.replaceWith(pos, pos + container.nodeSize, container.copy(Fragment.from(updated)));
  // Keep the container selected, so the inspector stays on it.
  return tr.setSelection(NodeSelection.create(tr.doc, pos));
}

// Applies a ready-made arrangement from the container's schema.
export function applyLayout(state: EditorState, registry: BlockRegistry, pos: number, layout: BlockLayout) {
  return setChildren(state, registry, pos, layout.children);
}

// The layout the container currently matches, if any: the inspector shows it as pressed.
export function currentLayout(container: PMNode, schema: BlockSchema): BlockLayout | undefined {
  return schema["x-rubrel"].layouts?.find(
    (layout) =>
      layout.children.length === container.childCount &&
      layout.children.every((props, index) =>
        Object.entries(props).every(([key, value]) => container.child(index).attrs[key] === value),
      ),
  );
}
