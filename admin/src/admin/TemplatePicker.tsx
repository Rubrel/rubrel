import { NativeSelect, NativeSelectOption, NativeSelectOptGroup } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { useRef, useState } from "react";
import { format } from "../i18n";
import { collectionPath, request } from "./api";
import { Labelled, Problems } from "./ui";

// Spec: F-EDIT-02, ADR 0080. What a new entry starts from. Whoever manages the templates chooses here the
// one that every new entry of the collection starts from.

export type Template = {
  id: string;
  name: string;
  description: string;
  shipped: boolean;
  data: Record<string, unknown>;
};

const words = {
  start: "Start from",
  blank: "A blank page",
  saved: "Saved by your team",
  shipped: "Ready-made",
  always: "Start every new entry here from this",
  usual: "Every new entry here starts from this.",
};

const w = (key: keyof typeof words) => format(words[key]);

export default function TemplatePicker(props: {
  collection: string;
  templates: Template[];
  // What the collection's new entries start from, "" for a blank page.
  start: string;
  canManage: boolean;
  value: string;
  onChoose: (id: string) => void;
  onStart: (id: string) => void;
}) {
  const { templates, value, start } = props;
  const box = useRef<HTMLDivElement>(null);
  const [error, setError] = useState<unknown>();
  const template = templates.find((candidate) => candidate.id === value);
  const always = () => {
    setError(undefined);
    request("PUT", `/admin${collectionPath(props.collection)}/templates/start`, { template: value }).then(
      () => {
        // The button is about to go: the focus stays with the choice.
        box.current?.querySelector("select")?.focus();
        props.onStart(value);
      },
      setError,
    );
  };
  return (
    <div ref={box} className="flex flex-col gap-2">
      <Labelled label={w("start")} help={template?.description}>
        {(control) => (
          <NativeSelect
            {...control}
            className="w-full"
            value={value}
            onChange={(e) => props.onChoose(e.target.value)}
          >
            <NativeSelectOption value="">{w("blank")}</NativeSelectOption>
            {[true, false].map((shipped) => (
              <NativeSelectOptGroup key={String(shipped)} label={shipped ? w("shipped") : w("saved")}>
                {templates
                  .filter((candidate) => candidate.shipped === shipped)
                  .map((candidate) => (
                    <NativeSelectOption key={candidate.id} value={candidate.id}>
                      {candidate.name}
                    </NativeSelectOption>
                  ))}
              </NativeSelectOptGroup>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      <p role="status" className="text-sm text-muted-foreground empty:hidden">
        {value && value === start ? w("usual") : ""}
      </p>
      {props.canManage && value !== start && (
        <Button variant="outline" size="sm" type="button" className="self-start" onClick={always}>
          {w("always")}
        </Button>
      )}
      <Problems error={error} />
    </div>
  );
}
