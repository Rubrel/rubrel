import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState } from "react";
import starters from "./collection-starters.json";
import type { Field, Model } from "./model";
import { Labelled } from "./ui";

// Spec: F-CONT-01, F-EDIT-02, ADR 0080. A new collection may start from ready-made fields. They are only
// where it starts: the collection then owns its model, edited like any other. The server's own tests compile
// each of them (core/model/starters_test.go).

const words = {
  start: "Start from",
  plain: "A title and a content field",
  help: "The fields can be changed at any time.",
};

export default function CollectionStarters({ onModel }: { onModel: (model?: Model) => void }) {
  const [key, setKey] = useState("");
  const chosen = starters.find((starter) => starter.key === key);
  return (
    <Labelled label={words.start} help={chosen ? `${chosen.about} ${words.help}` : words.help}>
      {(control) => (
        <NativeSelect
          {...control}
          className="w-full"
          value={key}
          onChange={(event) => {
            const next = starters.find((starter) => starter.key === event.target.value);
            setKey(event.target.value);
            onModel(next && { blueprints: [{ key: "default", fields: next.fields as Field[] }] });
          }}
        >
          <NativeSelectOption value="">{words.plain}</NativeSelectOption>
          {starters.map((starter) => (
            <NativeSelectOption key={starter.key} value={starter.key}>
              {starter.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
    </Labelled>
  );
}
