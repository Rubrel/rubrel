import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { lazy, Suspense, useState } from "react";
import type { Entry } from "../api";
import { useLoad } from "../load";
import { shapeOf, type Field, type Model } from "../model";
import { Labelled, Pending } from "../ui";
import { Choices } from "./FieldList";
import { entryChoices } from "./options";
import { m } from "./entry-messages";

// Spec: F-CONT-08: picking the entries a reference points to, among the collections it names.

type Option = { value: string; label: string; depth?: number };
type Target = Awaited<ReturnType<typeof entryChoices>>;

// The dialog that adds a term, fetched when it is first asked for (F-CONT-06).
const NewTerm = lazy(() => import("./NewTerm"));

// Where a term can be added from here: a classification this person may add to, whose terms have a name.
const growing = ({ collection }: Target) =>
  collection.classification &&
  collection.can_create &&
  !collection.read_only_fields?.includes("title") &&
  Boolean(shapeOf(collection.model as Model).title);

const optionsOf = (targets: Target[]): Option[] =>
  targets.flatMap(({ collection, entries }) =>
    entries.map(({ entry, name, depth }) => ({
      value: entry.id,
      label: targets.length > 1 ? `${name} (${collection.name})` : name,
      depth,
    })),
  );

type Props = { field: Field; value: unknown; onValue: (value: unknown) => void };

export default function Reference({ field, value, onValue }: Props) {
  const handles = field.to ?? [];
  const read = () => Promise.all(handles.map(entryChoices));
  const load = useLoad(handles.join(), read);
  const [adding, setAdding] = useState<Target>();
  const [made, setMade] = useState("");
  if (!load.data) return <Pending load={load} />;
  const targets = load.data;
  const known = optionsOf(targets);
  // A stored reference stays on screen even when the list does not hold it.
  const chosen = ([] as unknown[]).concat(value ?? []).map(String);
  const options = [
    ...known,
    ...chosen.filter((id) => !known.some((o) => o.value === id)).map((id) => ({ value: id, label: id })),
  ];
  // The new term is chosen at once, last in its list, until the site's own order is read again.
  const onMade = (entry: Entry, name: string) => {
    load.set(
      targets.map((t) => (t === adding ? { ...t, entries: [...t.entries, { entry, name, depth: 0 }] } : t)),
    );
    onValue(field.multiple ? [...chosen, entry.id] : entry.id);
    setMade(name);
    setAdding(undefined);
    read().then(load.set, () => undefined);
  };
  return (
    <>
      <Picker field={field} value={value} onValue={onValue} chosen={chosen} options={options} />
      {targets.filter(growing).map((target) => (
        <Button
          key={target.collection.handle}
          type="button"
          variant="outline"
          size="sm"
          className="mt-2"
          onClick={() => setAdding(target)}
        >
          {m("term.new", { name: target.collection.name })}
        </Button>
      ))}
      <p role="status" className="mt-2 text-sm text-success empty:hidden">
        {made && m("term.made", { name: made })}
      </p>
      {adding && (
        <Suspense>
          <NewTerm target={adding} onMade={onMade} onClose={() => setAdding(undefined)} />
        </Suspense>
      )}
    </>
  );
}

function Picker(props: Props & { chosen: string[]; options: Option[] }) {
  const { field, value, onValue, chosen, options } = props;
  const label = field.label || field.key || "";
  if (field.multiple) return <Choices legend={label} options={options} value={value} onValue={onValue} />;
  return (
    <Labelled label={field.required ? m("field.required", { field: label }) : label} help={field.help}>
      {(control) => (
        <NativeSelect
          {...control}
          className="w-full"
          required={field.required}
          value={chosen[0] ?? ""}
          onChange={(e) => onValue(e.target.value || undefined)}
        >
          <NativeSelectOption value="">{m("choice.none")}</NativeSelectOption>
          {options.map((o) => (
            <NativeSelectOption key={o.value} value={o.value}>
              {"– ".repeat(o.depth ?? 0) + o.label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
    </Labelled>
  );
}
