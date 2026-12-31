import { useState } from "react";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { collectionPath, request, type Collection } from "../api";
import { Problems } from "../ui";
import { format } from "../../i18n";

const words = {
  show: "Show related entries",
  help: "Pages list the entries an editor pinned, then those sharing the most terms. Saved at once.",
};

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
        {format(words.show)}
      </Label>
      <p id="related-help" className="text-xs text-muted-foreground">
        {format(words.help)}
      </p>
      <Problems error={error} />
    </>
  );
}
