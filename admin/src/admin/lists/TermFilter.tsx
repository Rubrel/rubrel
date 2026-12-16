import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState } from "react";
import { format, type Values } from "../../i18n";
import type { Collection } from "../api";
import { entryChoices } from "../entry/options";
import { useLoad } from "../load";
import type { Field } from "../model";
import { Problems } from "../ui";
import { pageOf } from "./entries-page";
import type { Listing } from "./Entries";

// Spec: F-CONT-06, ADR-0082: the entries of a collection, narrowed by the terms they carry. The server
// does the narrowing (the filter of ADR 0011), so every page of the list obeys it.

const words = {
  "terms.all": "Any {field}",
  "terms.label": "Filter by {field}",
  "terms.group": "Terms",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

type Term = { value: string; label: string; depth: number };
type Facet = { field: Field & { key: string }; terms: Term[] };

// The reference fields of the collection that point to classifications, with the terms to choose from.
async function facetsOf(collection: Collection): Promise<Facet[]> {
  const fields = new Map<string, Field & { key: string }>();
  for (const blueprint of collection.model?.blueprints ?? []) {
    for (const f of blueprint.fields) {
      if (f.type === "reference" && f.key) fields.set(f.key, { ...f, key: f.key });
    }
  }
  const facets: Facet[] = [];
  for (const field of fields.values()) {
    const targets = await Promise.all((field.to ?? []).map(entryChoices));
    const terms = targets
      .filter((target) => target.collection.classification)
      .flatMap(({ collection: c, entries }) =>
        entries.map(({ entry, name, depth }) => ({
          value: entry.id,
          label: targets.length > 1 ? `${name} (${c.name})` : name,
          depth,
        })),
      );
    if (terms.length > 0) facets.push({ field, terms });
  }
  return facets;
}

export default function TermFilter(props: { listing: Listing; onPage: (listing: Listing) => void }) {
  const { listing, onPage } = props;
  const { collection } = listing;
  const [failed, setFailed] = useState<unknown>(null);
  const onFilter = (filter: string) => {
    setFailed(null);
    pageOf(collection, listing.shape, undefined, filter).then(
      ({ entries, page }) => onPage({ ...listing, entries, next: page.next, filter: filter || undefined }),
      setFailed,
    );
  };
  const load = useLoad(`terms:${collection.handle}`, () => facetsOf(collection));
  const [chosen, setChosen] = useState<Record<string, string>>({});
  const choose = (field: Field & { key: string }, value: string) => {
    const next = { ...chosen, [field.key]: value };
    setChosen(next);
    const conditions = Object.entries(next)
      .filter(([, id]) => id)
      .map(([key, id]) => [
        key,
        collection.model?.blueprints.some((b) => b.fields.some((f) => f.key === key && f.multiple))
          ? { contains: id }
          : id,
      ]);
    onFilter(conditions.length ? JSON.stringify(Object.fromEntries(conditions)) : "");
  };
  if (!load.data?.length) return null;
  return (
    <>
      <div role="group" aria-label={w("terms.group")} className="admin-find">
        {load.data.map(({ field, terms }) => {
          const label = field.label || field.key;
          return (
            <NativeSelect
              key={field.key}
              className="w-full"
              aria-label={w("terms.label", { field: label })}
              value={chosen[field.key] ?? ""}
              onChange={(e) => choose(field, e.target.value)}
            >
              <NativeSelectOption value="">{w("terms.all", { field: label })}</NativeSelectOption>
              {terms.map((term) => (
                <NativeSelectOption key={term.value} value={term.value}>
                  {"– ".repeat(term.depth) + term.label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          );
        })}
      </div>
      <Problems error={failed} />
    </>
  );
}
