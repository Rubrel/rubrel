import { Button } from "@/components/ui/button";
import type { Collection, Entry } from "../api";
import { a } from "./action-words";
import { ACTS, allows, type Act } from "./actions";

// What can be done to the ticked entries, kept in reach at the foot of the window. A step applies to
// the ticked entries it fits; the question asked first says how many.
export default function BulkBar(props: {
  collection: Collection;
  entries: Entry[];
  busy: boolean;
  onAct: (act: Act, entries: Entry[]) => void;
  onClear: () => void;
}) {
  return (
    <div
      role="region"
      aria-label={a("bulk.label")}
      className="sticky bottom-3 z-10 flex w-full flex-wrap items-center gap-2 rounded-md border bg-popover p-2 shadow-overlay"
    >
      <p role="status" className="px-1 text-sm font-semibold">
        {a("bulk.selected", { count: props.entries.length })}
      </p>
      {ACTS.map((act) => {
        const fitting = props.entries.filter((e) => allows(props.collection, e, act));
        if (fitting.length === 0) return null;
        return (
          <Button
            key={act}
            type="button"
            size="sm"
            variant={act === "delete" ? "destructive" : "outline"}
            disabled={props.busy}
            onClick={() => props.onAct(act, fitting)}
          >
            {a(`act.${act}`)}
          </Button>
        );
      })}
      <Button type="button" size="sm" variant="ghost" className="ml-auto" onClick={props.onClear}>
        {a("bulk.clear")}
      </Button>
    </div>
  );
}
