import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState, type FormEvent } from "react";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { slugify } from "../model";
import { draftOf, modelOf, type DraftField } from "../modelling/draft";
import { Fields } from "../modelling/ModelFields";
import "../modelling/modelling.css";
import { Heading, Labelled, Pending, Problems, TextField } from "../ui";
import { createLibrary, deleteLibrary, listLibraries, updateLibrary, type Library } from "./libraries-api";
import { lm } from "./library-messages";

// Spec: F-MED-02, ADR-0090: the media libraries and their metadata blueprints, edited with the same
// field editor as a content model.

// The types of a file's metadata, as the server takes them.
const TYPES = ["text", "textarea", "number", "boolean", "date", "datetime", "select", "color"];

const fieldsOf = (library?: Library): DraftField[] =>
  draftOf({ blueprints: [{ key: "default", fields: library?.fields ?? [] }] })[0]?.fields ?? [];

function Editor({ library, onDone }: { library?: Library; onDone: (handle: string) => void }) {
  const [name, setName] = useState(library?.name ?? "");
  const [handle, setHandle] = useState(library?.handle ?? "");
  const [fields, setFields] = useState(() => fieldsOf(library));
  const [error, setError] = useState<unknown>(null);
  const run = <T,>(change: Promise<T>, then: (result: T) => void) => {
    setError(null);
    change.then(then, setError);
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const blueprint = modelOf([{ key: "default", fields }]).blueprints[0]?.fields ?? [];
    const next = { handle: handle || slugify(name), name, fields: blueprint };
    run((library ? updateLibrary : createLibrary)(next), (saved) => onDone(saved.handle));
  };
  const remove = async () => {
    if (library && (await confirmAction(lm("libraries.delete.confirm", { name: library.name })))) {
      run(deleteLibrary(library.handle), () => onDone(""));
    }
  };
  return (
    <form onSubmit={submit} className="flex w-full max-w-xl flex-col items-start gap-4">
      <TextField label={lm("libraries.name")} required maxLength={100} value={name} onValue={setName} />
      {!library && (
        <TextField
          label={lm("libraries.handle")}
          help={lm("libraries.handle.help")}
          maxLength={40}
          value={handle}
          placeholder={slugify(name)}
          onValue={setHandle}
        />
      )}
      <fieldset className="admin-group w-full">
        <legend>{lm("libraries.fields")}</legend>
        <p className="text-xs text-muted-foreground">{lm("libraries.fields.help")}</p>
        <Fields fields={fields} targets={[]} types={TYPES} plain onFields={setFields} />
      </fieldset>
      <div className="flex flex-wrap gap-2">
        <Button type="submit">{lm("libraries.save")}</Button>
        {library && library.handle !== "default" && (
          <Button variant="outline" type="button" onClick={() => void remove()}>
            {lm("libraries.delete")}
          </Button>
        )}
      </div>
      <Problems error={error} />
    </form>
  );
}

export default function Libraries() {
  const load = useLoad("libraries", listLibraries);
  // The handle of the library being changed, "" for a new one, and how often one was saved.
  const [handle, setHandle] = useState("default");
  const [saves, setSaves] = useState(0);
  const all = load.data?.libraries;
  if (!all) return <Pending load={load} />;
  const done = (next: string) => {
    setHandle(next);
    setSaves(saves + 1);
    load.reload();
  };
  return (
    <>
      <Heading>{lm("libraries.title")}</Heading>
      {!load.data?.can_manage ? (
        <p>{lm("libraries.denied")}</p>
      ) : (
        <>
          <Labelled label={lm("libraries.edit")}>
            {(control) => (
              <NativeSelect {...control} value={handle} onChange={(e) => setHandle(e.target.value)}>
                {all.map((library) => (
                  <NativeSelectOption key={library.handle} value={library.handle}>
                    {library.name}
                  </NativeSelectOption>
                ))}
                <NativeSelectOption value="">{lm("libraries.new")}</NativeSelectOption>
              </NativeSelect>
            )}
          </Labelled>
          <p role="status" className="text-xs text-muted-foreground">
            {saves > 0 && lm("libraries.saved")}
          </p>
          <Editor
            key={`${handle}/${saves}`}
            library={all.find((library) => library.handle === handle)}
            onDone={done}
          />
        </>
      )}
    </>
  );
}
