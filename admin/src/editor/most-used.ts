import type { Editor } from "@tiptap/core";
import { dragFromInserter } from "./inserter-drag";
import type { InserterGroup } from "./inserter-items";
import { recordUse, withMostUsed } from "./inserter-usage";
import type { Entry } from "./SearchList";
import type { BlockDocument } from "./types";

// What the inserter does beyond listing blocks (K8): the most used section, counting what is
// inserted, and dragging onto the page. A chunk of its own, fetched with the inserter.
export { dragFromInserter };

export type BlockEntry = Entry & { content: BlockDocument };

// The block groups with their entries counted when chosen and, in the panel, draggable; and with the
// most used blocks first when nothing is searched.
export function decorate(
  editor: Editor,
  groups: InserterGroup<BlockEntry>[],
  query: string,
  draggable: boolean,
): InserterGroup<Entry>[] {
  const counted = groups.map((group) => ({
    ...group,
    items: group.items.map((entry) => ({
      ...entry,
      choose: () => {
        recordUse(entry.key);
        entry.choose();
      },
      drag: draggable ? dragFromInserter(editor, [entry.content]) : undefined,
    })),
  }));
  return draggable ? withMostUsed(counted, query, "Most used") : counted;
}
