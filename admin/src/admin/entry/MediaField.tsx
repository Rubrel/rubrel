import { Button } from "@/components/ui/button";
import { useEffect, useState } from "react";
import type { MediaFile } from "../../editor/types";
import type { Field } from "../model";
import { get, pick } from "../media/library-host";
import { m } from "./entry-messages";

// Spec: F-CONT-04, F-MED-01, ADR-0049: the files a media field holds, chosen in the library.

function Chosen({ id, onRemove }: { id: string; onRemove: () => void }) {
  const [file, setFile] = useState<MediaFile | null | undefined>(undefined);
  useEffect(() => {
    get(id).then(setFile, () => setFile(null));
  }, [id]);
  if (file === undefined) return <li role="status">{m("field.loading")}</li>;
  const name = file?.name ?? m("media.unknown");
  return (
    <li className="admin-file">
      {file?.preview && <img src={file.preview} alt="" />}
      <span>{name}</span>
      <Button variant="outline" type="button" onClick={onRemove}>
        {m("media.remove", { name })}
      </Button>
    </li>
  );
}

type Props = { field: Field; value: unknown; onValue: (value: unknown) => void };

export default function MediaField({ field, value, onValue }: Props) {
  const label = field.label || field.key || "";
  const chosen = ([] as unknown[]).concat(value ?? []).map(String);
  const kind = field.accept === "image" ? "image" : "file";
  const report = (ids: string[]) => onValue(field.multiple ? (ids.length ? ids : undefined) : ids[0]);
  const choose = async () => {
    // An image field offers images; any other field the whole library.
    const file = await pick(field.accept === "image" ? "image" : undefined);
    if (file && !chosen.includes(file.id)) report(field.multiple ? [...chosen, file.id] : [file.id]);
  };
  return (
    <fieldset className="admin-group">
      <legend>{field.required ? m("field.required", { field: label }) : label}</legend>
      {field.help && <p className="text-xs text-muted-foreground">{field.help}</p>}
      {chosen.length > 0 && (
        <ul className="admin-files">
          {chosen.map((id) => (
            <Chosen key={id} id={id} onRemove={() => report(chosen.filter((other) => other !== id))} />
          ))}
        </ul>
      )}
      <Button variant="outline" type="button" onClick={() => void choose()}>
        {m(kind === "image" ? "media.choose.image" : "media.choose", { field: label })}
      </Button>
    </fieldset>
  );
}
