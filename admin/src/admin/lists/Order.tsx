import { Button } from "@/components/ui/button";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { format, type Values } from "../../i18n";
import { collectionPath, entryPath, request, type Collection, type Entry } from "../api";
import { useLoad } from "../load";
import type { EntryShape } from "../model";
import { Pending, Problems, EmptyState } from "../ui";
import { nameOf } from "./name";
import { allowed, isTree, normalized, placeOf, planned, type Move, type Row } from "./placement";
import "./placement.css";

// Spec: F-CONT-01, F-CONT-06, ADR-0082: the order of a collection sorted by hand or as a tree, set with
// buttons and Alt plus an arrow key. Placing siblings goes online at once; changing a parent is an edit
// of the entry's working copy, shown on the site once it is published.

const words = {
  "order.title": "Order of {name}",
  "order.help":
    "Move an entry with its buttons, or with Alt and an arrow key while one of them has the focus. Placing entries among their siblings is saved at once and shown on the site.",
  "order.helpTree":
    " Moving an entry under another or out of one changes its parent: that change reaches the site when the entry is published.",
  "order.done": "Done",
  "order.up": "Move up",
  "order.down": "Move down",
  "order.indent": "Move under the one above",
  "order.outdent": "Move out of its parent",
  "order.action": "{action}: {name}",
  "order.placed": "{name} is number {number} of {count}.",
  "order.reparented": "{name} moved. Its new place reaches the site when it is published.",
  "order.tooMany": "Too many entries to order here: place at most 1,000 at a time through the API.",
  "order.none": "Nothing to order yet.",
  "order.list": "Entries",
};

const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

const MOVES: Move[] = ["up", "down", "indent", "outdent"];
// A page holds 100 entries and a call places 1,000 at most (ADR 0078).
const PAGES = 10;

type Sheet = { rows: Row[] } | { tooMany: true };

async function rowsOf(collection: Collection, shape: EntryShape, tree: boolean): Promise<Sheet> {
  const fields = ["slug", ...(shape.title ? ["title"] : []), ...(tree ? ["parent"] : [])].join(",");
  const rows: Row[] = [];
  let after = "";
  for (let page = 0; page < PAGES; page++) {
    const query = new URLSearchParams({
      fields,
      "page[size]": "100",
      ...(after ? { "page[after]": after } : {}),
    });
    const body = await request<{ entries: Entry[]; page: { next?: string } }>(
      "GET",
      `${collectionPath(collection.handle)}/entries?${query}`,
    );
    rows.push(
      ...body.entries.map((e) => ({
        id: e.id,
        name: nameOf(shape, e),
        parent: String(e.data?.parent ?? ""),
      })),
    );
    if (!body.page.next) return { rows: normalized(rows, tree) };
    after = body.page.next;
  }
  return { tooMany: true };
}

// The parent lives in the entry's data: read the entry as it is, change one key, write it back.
// What the role may not write is not sent back, as the entry editor does.
async function reparent(handle: string, id: string, parent: string, readOnly: string[]) {
  const path = entryPath(handle, id);
  const entry = await request<Entry>("GET", path);
  const data = Object.fromEntries(
    Object.entries(entry.data ?? {}).filter(([key]) => !readOnly.includes(key)),
  );
  if (parent) data.parent = parent;
  else delete data.parent;
  await request("PUT", path, { revision: entry.revision, data });
}

const KEYS: Record<string, Move> = {
  ArrowUp: "up",
  ArrowDown: "down",
  ArrowRight: "indent",
  ArrowLeft: "outdent",
};

type EditorProps = {
  collection: Collection;
  tree: boolean;
  initial: Row[];
  onFailure: (error: unknown) => void;
  onChanged: () => void;
};

function Rows(props: {
  rows: Row[];
  parent: string;
  may: (id: string) => Record<Move, boolean>;
  onMove: (id: string, move: Move) => void;
}) {
  const { rows, parent, may, onMove } = props;
  const children = rows.filter((row) => row.parent === parent);
  if (children.length === 0) return null;
  return (
    <ol className="admin-order">
      {children.map((row) => {
        const allowedMoves = may(row.id);
        const keys = (event: KeyboardEvent) => {
          const move = event.altKey ? KEYS[event.key] : undefined;
          if (!move) return;
          event.preventDefault();
          if (allowedMoves[move]) onMove(row.id, move);
        };
        return (
          <li key={row.id} data-id={row.id}>
            <div className="admin-order-row" onKeyDown={keys}>
              <span className="admin-order-name">{row.name}</span>
              <span className="admin-order-actions">
                {MOVES.filter(
                  (move) => move === "up" || move === "down" || allowedMoves.indent || allowedMoves.outdent,
                ).map((move) => (
                  <Button
                    variant="outline"
                    key={move}
                    type="button"

                    data-move={move}
                    disabled={!allowedMoves[move]}
                    aria-label={w("order.action", {
                      action: w(`order.${move}`),
                      name: row.name,
                    })}
                    onClick={() => onMove(row.id, move)}
                  >
                    {w(`order.${move}`)}
                  </Button>
                ))}
              </span>
            </div>
            <Rows {...props} parent={row.id} />
          </li>
        );
      })}
    </ol>
  );
}

function Editor({ collection, tree, initial, onFailure, onChanged }: EditorProps) {
  const [rows, setRows] = useState(initial);
  const [said, setSaid] = useState("");
  const busy = useRef(false);
  const list = useRef<HTMLDivElement>(null);
  const focus = useRef<{ id: string; move: Move } | null>(null);
  // Once the rows are drawn again the focus goes back to the button just used, or to the row's next one.
  useEffect(() => {
    const target = focus.current;
    focus.current = null;
    if (!target) return;
    const row = list.current?.querySelector(`li[data-id="${CSS.escape(target.id)}"] > .admin-order-row`);
    (
      row?.querySelector<HTMLButtonElement>(`[data-move="${target.move}"]:not(:disabled)`) ??
      row?.querySelector<HTMLButtonElement>("button:not(:disabled)")
    )?.focus();
  }, [rows]);
  const move = async (id: string, how: Move) => {
    if (busy.current) return;
    busy.current = true;
    const plan = planned(rows, id, how);
    try {
      if (plan.parent !== undefined)
        await reparent(collection.handle, id, plan.parent, collection.read_only_fields ?? []);
      await request("POST", `${collectionPath(collection.handle)}/reorder`, {
        ids: plan.siblings,
      });
      focus.current = { id, move: how };
      setRows(plan.rows);
      const name = (rows.find((row) => row.id === id) as Row).name;
      setSaid(
        plan.parent === undefined
          ? w("order.placed", { name, ...placeOf(plan.rows, id) })
          : w("order.reparented", { name }),
      );
      onChanged();
    } catch (error) {
      // A move that half happened is read again from the server.
      onFailure(error);
    } finally {
      busy.current = false;
    }
  };
  const may = (id: string) => allowed(rows, id, tree);
  return (
    <div ref={list} aria-label={w("order.list")}>
      <p role="status" className="text-xs text-muted-foreground">
        {said}
      </p>
      <Rows rows={rows} parent="" may={may} onMove={move} />
    </div>
  );
}

export default function Order({
  collection,
  shape,
  onClose,
}: {
  collection: Collection;
  shape: EntryShape;
  onClose: (changed: boolean) => void;
}) {
  const tree = isTree(collection);
  const load = useLoad(`order:${collection.handle}`, () => rowsOf(collection, shape, tree));
  const [error, setError] = useState<unknown>(null);
  const changed = useRef(false);
  const sheet = load.data;
  const done = () => {
    onClose(changed.current);
    // The panel is gone: the focus goes back to the top of the screen.
    queueMicrotask(() => document.querySelector<HTMLElement>("[data-screen-title]")?.focus());
  };
  return (
    <section aria-labelledby="order-title" className="admin-order-panel">
      <h2 id="order-title">{w("order.title", { name: collection.name })}</h2>
      <p className="text-xs text-muted-foreground">{w("order.help") + (tree ? w("order.helpTree") : "")}</p>
      <Problems error={error} />
      {!sheet ? (
        <Pending load={load} />
      ) : "tooMany" in sheet ? (
        <EmptyState>{w("order.tooMany")}</EmptyState>
      ) : sheet.rows.length === 0 ? (
        <EmptyState>{w("order.none")}</EmptyState>
      ) : (
        <Editor
          collection={collection}
          tree={tree && !collection.read_only_fields?.includes("parent")}
          initial={sheet.rows}
          onChanged={() => (changed.current = true)}
          onFailure={(failure) => {
            changed.current = true;
            setError(failure);
            load.reload();
          }}
        />
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="button" onClick={done}>
          {w("order.done")}
        </Button>
      </div>
    </section>
  );
}
