import { collectionPath, request, type Collection, type Entry } from "../api";
import { useLoad } from "../load";
import type { Field } from "../model";
import { Labelled, Pending } from "../ui";
import { Choices } from "./FieldList";
import { m } from "./entry-messages";

// Spec: F-CONT-08: picking the entries a reference points to, among the collections it names.

type Option = { value: string; label: string };

// The most recently changed entries of each target; more than these wait for a search box.
const LIMIT = 100;

async function optionsOf(handle: string, several: boolean): Promise<Option[]> {
  const path = collectionPath(handle);
  const collection = await request<Collection>("GET", path);
  const titled = collection.model?.blueprints.some((b) => b.fields.some((f) => f.key === "title"));
  const query = new URLSearchParams({
    fields: titled ? "slug,title" : "slug",
    sort: "-updated_at",
    "page[size]": String(LIMIT),
  });
  const { entries } = await request<{ entries: Entry[] }>("GET", `${path}/entries?${query}`);
  return entries.map((e) => {
    const name = String(e.data?.title || e.slug);
    return { value: e.id, label: several ? `${name} (${collection.name})` : name };
  });
}

export function Reference(props: { field: Field; value: unknown; onValue: (value: unknown) => void }) {
  const { field, value, onValue } = props;
  const targets = field.to ?? [];
  const load = useLoad(targets.join(), () =>
    Promise.all(targets.map((handle) => optionsOf(handle, targets.length > 1))).then((all) => all.flat()),
  );
  const label = field.label || field.key || "";
  if (!load.data) return <Pending load={load} />;
  // A stored reference stays on screen even when the list does not hold it.
  const chosen = ([] as unknown[]).concat(value ?? []).map(String);
  const known = new Set(load.data.map((o) => o.value));
  const options = [
    ...load.data,
    ...chosen.filter((id) => !known.has(id)).map((id) => ({ value: id, label: id })),
  ];
  if (field.multiple) return <Choices legend={label} options={options} value={value} onValue={onValue} />;
  return (
    <Labelled label={field.required ? m("field.required", { field: label }) : label} help={field.help}>
      {(control) => (
        <select
          {...control}
          className="admin-input"
          required={field.required}
          value={chosen[0] ?? ""}
          onChange={(e) => onValue(e.target.value || undefined)}
        >
          <option value="">{m("choice.none")}</option>
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      )}
    </Labelled>
  );
}
