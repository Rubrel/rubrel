import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { format, type Values } from "../../i18n";
import { request } from "../api";
import { useLoad } from "../load";
import { slugify, type Field } from "../model";
import { Heading, Pending, Problems, TextField } from "../ui";
import { draftOf, modelOf } from "./draft";
import { m } from "./messages";
import { Fields } from "./ModelFields";
import type { Target } from "./Settings";
import "../entry/fields.css";
import "./modelling.css";

// Words only this screen says, so they travel with it.
const words = {
  "sets.intro": "Fields shared by several blueprints. A change reaches every collection that includes them.",
  "sets.name": "Name of the field set",
  "sets.add": "Add a field set",
  "sets.save": "Save {set}",
  "sets.delete": "Delete {set}",
  "sets.saved": "{set} is saved.",
};
const w = (key: keyof typeof words, values?: Values) => format(words[key], values);

// Spec: F-CONT-03, F-CONT-09: the field sets. A change that would lose data is refused by the server.

type FieldSet = { handle: string; name: string; version: number; fields: Field[] };
type Loaded = { sets: FieldSet[]; targets: Target[] };

const pathOf = (handle: string) => `/field-sets/${encodeURIComponent(handle)}`;

function Editor(props: { set: FieldSet; targets: Target[]; onChanged: () => void }) {
  const { set } = props;
  const [name, setName] = useState(set.name);
  const [fields, setFields] = useState(
    () => draftOf({ blueprints: [{ key: "default", fields: set.fields }] })[0]?.fields ?? [],
  );
  const [error, setError] = useState<unknown>(null);
  const [saved, setSaved] = useState(false);
  const send = (action: () => Promise<unknown>, done: () => void) => {
    setError(null);
    setSaved(false);
    action().then(done, setError);
  };
  const save = () =>
    send(
      () =>
        request("PUT", pathOf(set.handle), {
          based_on: set.version,
          name,
          fields: modelOf([{ key: "default", fields }]).blueprints[0]?.fields,
        }),
      () => {
        setSaved(true);
        props.onChanged();
      },
    );
  return (
    <details className="admin-field-row">
      <summary className="admin-field-head">{set.name}</summary>
      <div className="admin-field-settings">
        <TextField label={w("sets.name")} value={name} onValue={setName} />
        <Fields fields={fields} targets={props.targets} onFields={setFields} />
        <Problems error={error} />
        <p role="status">{saved && w("sets.saved", { set: name })}</p>
        <div className="flex w-full flex-wrap items-end gap-3">
          <Button type="button" onClick={save}>
            {w("sets.save", { set: set.name })}
          </Button>
          <Button
            variant="outline"
            type="button"

            onClick={() => send(() => request("DELETE", pathOf(set.handle)), props.onChanged)}
          >
            {w("sets.delete", { set: set.name })}
          </Button>
        </div>
      </div>
    </details>
  );
}

function NewSet({ onChanged }: { onChanged: () => void }) {
  const [name, setName] = useState("");
  const [error, setError] = useState<unknown>(null);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    request("POST", "/field-sets", { handle: slugify(name), name, fields: [] }).then(() => {
      setName("");
      onChanged();
    }, setError);
  };
  return (
    <form className="flex w-full flex-wrap items-end gap-3" aria-label={w("sets.add")} onSubmit={submit}>
      <TextField label={w("sets.name")} required value={name} onValue={setName} />
      <Button variant="outline" type="submit">
        {w("sets.add")}
      </Button>
      <Problems error={error} />
    </form>
  );
}

async function loadSets(): Promise<Loaded> {
  const [sets, all] = await Promise.all([
    request<{ field_sets: FieldSet[] }>("GET", "/field-sets"),
    request<{ collections: Target[] }>("GET", "/collections"),
  ]);
  return { sets: sets.field_sets, targets: all.collections };
}

export default function FieldSets() {
  const load = useLoad("field-sets", loadSets);
  const data = load.data;
  const reload = () => void loadSets().then(load.set);
  return (
    <>
      <Heading>{m("sets.title")}</Heading>
      <p>{w("sets.intro")}</p>
      {!data ? (
        <Pending load={load} />
      ) : (
        <div className="admin-modelling">
          {data.sets.map((set) => (
            <Editor
              key={`${set.handle}-${set.version}`}
              set={set}
              targets={data.targets}
              onChanged={reload}
            />
          ))}
          <NewSet onChanged={reload} />
        </div>
      )}
    </>
  );
}
