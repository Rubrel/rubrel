import { useState } from "react";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { collectionPath, request, type Collection } from "../api";
import { Problems } from "../ui";
import { m } from "./messages";

// Spec: F-RECH-03, ADR-0093: whether the entries of a collection show related entries. Saved at once: it
// is not part of the content model.
export function RelatedSetting({ collection }: { collection: Collection }) {
  const [on, setOn] = useState(!!collection.related);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const save = (related: boolean) => {
    setBusy(true);
    setError(null);
    request<Collection>("PATCH", collectionPath(collection.handle), { related })
      .then(() => setOn(related), setError)
      .finally(() => setBusy(false));
  };
  return (
    <>
      <Label>
        <Checkbox checked={on} disabled={busy} onCheckedChange={save} aria-describedby="related-help" />
        {m("related.setting")}
      </Label>
      <p id="related-help" className="text-xs text-muted-foreground">
        {m("related.setting.help")}
      </p>
      <Problems error={error} />
    </>
  );
}
