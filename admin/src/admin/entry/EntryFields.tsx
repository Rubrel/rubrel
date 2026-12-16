import { useState } from "react";
import { useHelpedFields } from "../help/catalog";
import type { Field } from "../model";
import { FieldList } from "./FieldList";
import "./fields.css";

// The fields of an entry beside its title and document: a chunk of its own, fetched with an entry.
export default function EntryFields(props: {
  collection: string;
  fields: Field[];
  initial: Record<string, unknown>;
  readOnly: string[];
  onValue: (key: string, value: unknown) => void;
}) {
  const [data, setData] = useState(props.initial);
  const fields = useHelpedFields(props.collection, props.fields);
  return (
    <FieldList
      fields={fields}
      data={data}
      readOnly={props.readOnly}
      onData={(next, key) => {
        setData(next);
        props.onValue(key, next[key]);
      }}
    />
  );
}
