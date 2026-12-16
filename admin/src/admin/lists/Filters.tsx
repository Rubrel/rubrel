import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { useState, type FormEvent } from "react";
import { format, type Values } from "../../i18n";
import type { Collection } from "../api";
import { AdminDialog } from "../modal";
import type { EntryShape } from "../model";
import { TextField } from "../ui";
import { EVERYTHING, keepViews, sameView, savedViews, type View } from "./list-view";
import { l } from "./words";

// Search, status, order and saved views of a list (ADR 0089).

const words = {
  "sort.label": "Sort by",
  "sort.-updated_at": "Recently modified",
  "sort.updated_at": "Least recently modified",
  "sort.-created_at": "Newest first",
  "sort.created_at": "Oldest first",
  "sort.slug": "Address, A to Z",
  "sort.title": "Title, A to Z",
  "views.label": "Saved views",
  "views.none": "Saved views…",
  "views.save": "Save view",
  "views.delete": "Delete view",
  "views.name": "Name of the view",
  "views.title": "Save this view",
  "views.hint": "Kept in this browser.",
  "views.keep": "Save",
  "views.cancel": "Cancel",
  "views.reset": "Reset filters",
};
type Key = keyof typeof words;
const w = (key: Key, values?: Values) => format(words[key], values);

const STATUSES = [
  ["", "entries.all"],
  ["draft", "entries.drafts"],
  ["in_review", "status.in_review"],
  ["scheduled", "status.scheduled"],
  ["published", "entries.published"],
  ["archived", "status.archived"],
] as const;

function sortsOf(shape: EntryShape): [string, Key][] {
  const sorts: [string, Key][] = [
    ["-updated_at", "sort.-updated_at"],
    ["updated_at", "sort.updated_at"],
    ["-created_at", "sort.-created_at"],
    ["created_at", "sort.created_at"],
    ["slug", "sort.slug"],
  ];
  // Only an indexed field sorts (ADR 0011).
  if (shape.title?.indexed) sorts.push([shape.title.key, "sort.title"]);
  return sorts;
}

type Props = {
  collection: Collection;
  shape: EntryShape;
  view: View;
  onView: (view: View) => void;
};

function SaveDialog({ onSave, onClose }: { onSave: (name: string) => void; onClose: () => void }) {
  const [name, setName] = useState("");
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (name.trim()) onSave(name.trim());
  };
  return (
    <AdminDialog title={w("views.title")} onClose={onClose}>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <TextField label={w("views.name")} help={w("views.hint")} required value={name} onValue={setName} />
        <div className="flex justify-end gap-2">
          <Button variant="outline" type="button" onClick={onClose}>
            {w("views.cancel")}
          </Button>
          <Button type="submit">{w("views.keep")}</Button>
        </div>
      </form>
    </AdminDialog>
  );
}

function SavedViews({ collection, view, onView }: Props) {
  const [views, setViews] = useState(() => savedViews(collection.handle));
  const [naming, setNaming] = useState(false);
  const current = views.find((saved) => sameView(saved, view));
  const narrowed = !sameView(view, EVERYTHING);
  const keep = (next: typeof views) => {
    setViews(next);
    keepViews(collection.handle, next);
  };
  return (
    <>
      {views.length > 0 && (
        <NativeSelect
          aria-label={w("views.label")}
          value={current?.name ?? ""}
          onChange={(e) => {
            const found = views.find((saved) => saved.name === e.target.value);
            if (found)
              onView({ query: found.query, status: found.status, sort: found.sort, terms: found.terms });
          }}
        >
          <NativeSelectOption value="">{w("views.none")}</NativeSelectOption>
          {views.map((saved) => (
            <NativeSelectOption key={saved.name} value={saved.name}>
              {saved.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
      {narrowed && !current && (
        <Button variant="ghost" type="button" onClick={() => setNaming(true)}>
          {w("views.save")}
        </Button>
      )}
      {current && (
        <Button variant="ghost" type="button" onClick={() => keep(views.filter((v) => v !== current))}>
          {w("views.delete")}
        </Button>
      )}
      {narrowed && (
        <Button variant="ghost" type="button" onClick={() => onView(EVERYTHING)}>
          {w("views.reset")}
        </Button>
      )}
      {naming && (
        <SaveDialog
          onClose={() => setNaming(false)}
          onSave={(name) => {
            keep([...views.filter((v) => v.name !== name), { ...view, name }]);
            setNaming(false);
          }}
        />
      )}
    </>
  );
}

export default function Filters(props: Props) {
  const { collection, shape, view, onView } = props;
  return (
    <div className="flex w-full flex-col gap-3">
      <ToggleGroup
        variant="outline"
        className="flex-wrap"
        aria-label={l("entries.filters")}
        value={[view.status]}
        onValueChange={(next) => next[0] !== undefined && onView({ ...view, status: next[0] as string })}
      >
        {STATUSES.map(([value, label]) => (
          <ToggleGroupItem key={value} value={value}>
            {l(label)}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      <div className="flex flex-wrap items-center gap-2">
        <Input
          type="search"
          className="max-w-xs flex-1 basis-56"
          aria-label={l("entries.search")}
          placeholder={l("entries.search")}
          value={view.query}
          onChange={(e) => onView({ ...view, query: e.target.value })}
        />
        {/* A collection sorted by hand or as a tree keeps the order its editors gave (ADR 0078). */}
        {collection.sort === "date" && (
          <NativeSelect
            aria-label={w("sort.label")}
            value={view.sort || "-updated_at"}
            onChange={(e) =>
              onView({ ...view, sort: e.target.value === "-updated_at" ? "" : e.target.value })
            }
          >
            {sortsOf(shape).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {w(label)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
        <SavedViews {...props} />
      </div>
    </div>
  );
}
