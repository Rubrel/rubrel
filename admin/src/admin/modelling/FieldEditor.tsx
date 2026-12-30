import { confirmAction } from "../confirm";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { useEffect, useRef, useState } from "react";
import { collectionPath, request, type Collection } from "../api";
import { useLoad } from "../load";
import type { Model } from "../model";
import { slugify } from "../model";
import { guardLeave, href } from "../router";
import { Heading, Labelled, Pending, TextField } from "../ui";
import { draftOf, modelOf, renamesOf, type DraftBlueprint } from "./draft";
import { Fields } from "./ModelFields";
import { History } from "./History";
import { m } from "./messages";
import { RelatedSetting } from "./RelatedSetting";
import { Save } from "./Save";
import type { Target } from "./Settings";
import "../entry/fields.css";
import "./modelling.css";

type Loaded = { collection: Collection; targets: Target[]; sets: Target[] };

// Spec: F-CONT-02, F-CONT-05, F-CONT-09, ADR-0050: the content model of a collection.

function Blueprints(props: {
  blueprints: DraftBlueprint[];
  at: number;
  onAt: (at: number) => void;
  onChange: (blueprints: DraftBlueprint[]) => void;
}) {
  const { blueprints, at, onAt, onChange } = props;
  const current = blueprints[at] as DraftBlueprint;
  const add = () => {
    const number = blueprints.length + 1;
    const label = m("blueprint.new", { number });
    onChange([...blueprints, { key: slugify(label), label, fields: [] }]);
    onAt(blueprints.length);
  };
  return (
    <div className="flex w-full flex-wrap items-end gap-3">
      {blueprints.length > 1 && (
        <>
          <Labelled label={m("blueprint.choose")}>
            {(control) => (
              <NativeSelect
                {...control}
                className="w-full"
                value={at}
                onChange={(e) => onAt(Number(e.target.value))}
              >
                {blueprints.map((b, i) => (
                  <NativeSelectOption key={b.key} value={i}>
                    {b.label || b.key}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </Labelled>
          <TextField
            label={m("blueprint.name")}
            value={current.label ?? ""}
            onValue={(label) => onChange(blueprints.map((b, i) => (i === at ? { ...b, label } : b)))}
          />
          <Button
            variant="outline"
            type="button"

            onClick={() => {
              onAt(0);
              onChange(blueprints.filter((_, i) => i !== at));
            }}
          >
            {m("blueprint.remove")}
          </Button>
        </>
      )}
      <Button variant="outline" type="button" onClick={add}>
        {m("blueprint.add")}
      </Button>
    </div>
  );
}

// Leaving with unsaved fields asks first.
function useUnsaved() {
  const dirty = useRef(false);
  useEffect(() => {
    const unload = (event: BeforeUnloadEvent) => dirty.current && event.preventDefault();
    window.addEventListener("beforeunload", unload);
    const release = guardLeave(async () => !dirty.current || confirmAction(m("save.leave")));
    return () => {
      release();
      window.removeEventListener("beforeunload", unload);
    };
  }, []);
  const mark = (value: boolean) => {
    dirty.current = value;
  };
  return mark;
}

function Draft(props: Loaded & { onSaved: (c: Collection) => void }) {
  const definition = props.collection.definition as Model;
  const [blueprints, setBlueprints] = useState(() => draftOf(definition));
  const [at, setAt] = useState(0);
  const unsaved = useUnsaved();
  const change = (next: DraftBlueprint[]) => {
    unsaved(true);
    setBlueprints(next);
  };
  const current = blueprints[at] as DraftBlueprint;
  return (
    <div className="admin-modelling">
      <Blueprints blueprints={blueprints} at={at} onAt={setAt} onChange={change} />
      <Fields
        key={at}
        fields={current.fields}
        targets={props.targets}
        sets={props.sets}
        onFields={(fields) => change(blueprints.map((b, i) => (i === at ? { ...b, fields } : b)))}
      />
      <Save
        collection={props.collection}
        draft={() => ({ model: modelOf(blueprints, definition.extra), migrations: renamesOf(blueprints) })}
        onSaved={(saved) => {
          unsaved(false);
          props.onSaved(saved);
        }}
      />
    </div>
  );
}

export default function FieldEditor({ collection }: { collection: string }) {
  const [saved, setSaved] = useState(0);
  const load = useLoad(collection, async (): Promise<Loaded> => {
    const [found, all, sets] = await Promise.all([
      request<Collection>("GET", collectionPath(collection)),
      request<{ collections: Collection[] }>("GET", "/collections"),
      request<{ field_sets: Target[] }>("GET", "/field-sets"),
    ]);
    return { collection: found, targets: all.collections, sets: sets.field_sets };
  });
  if (!load.data) return <Pending load={load} />;
  const { data, set } = load;
  const onSaved = (next: Collection) => {
    set({ ...data, collection: next });
    setSaved(next.schema_version ?? 0);
  };
  return (
    <>
      <p className="flex w-full flex-wrap items-end gap-3">
        <a href={href.entries(collection)}>{m("fields.back", { collection: data.collection.name })}</a>
        <a href={href.fieldSets()}>{m("sets.title")}</a>
      </p>
      <Heading>{m("fields.title", { collection: data.collection.name })}</Heading>
      <p role="status">{saved > 0 && m("save.done", { version: saved })}</p>
      <Draft
        key={data.collection.schema_version}
        collection={data.collection}
        targets={data.targets}
        sets={data.sets}
        onSaved={onSaved}
      />
      {!data.collection.kind && <RelatedSetting collection={data.collection} />}
      <History collection={data.collection} onSaved={onSaved} />
    </>
  );
}
