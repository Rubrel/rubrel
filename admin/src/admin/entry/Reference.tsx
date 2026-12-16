import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useLoad } from "../load";
import type { Field } from "../model";
import { Labelled, Pending } from "../ui";
import { Choices } from "./FieldList";
import { entryChoices } from "./options";
import { m } from "./entry-messages";

// Spec: F-CONT-08: picking the entries a reference points to, among the collections it names.

type Option = { value: string; label: string; depth?: number };

async function optionsOf(handle: string, several: boolean): Promise<Option[]> {
  const { collection, entries } = await entryChoices(handle);
  return entries.map(({ entry, name, depth }) => ({
    value: entry.id,
    label: several ? `${name} (${collection.name})` : name,
    depth,
  }));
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
  const options: Option[] = [
    ...load.data,
    ...chosen.filter((id) => !known.has(id)).map((id) => ({ value: id, label: id })),
  ];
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
