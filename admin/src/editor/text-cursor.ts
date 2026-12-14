import type { Node } from "@tiptap/pm/model";

// Position inside the first text block from `from` on, where the cursor goes after inserting a
// container (the first column of new columns), as the editor would after creating an empty paragraph.
export function firstTextblock(doc: Node, from: number, to = doc.content.size): number | null {
  let target: number | null = null;
  doc.nodesBetween(from, to, (node, pos) => {
    if (target !== null) return false;
    if (node.isTextblock) target = pos + 1;
    return target === null;
  });
  return target;
}
