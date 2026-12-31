import { Button } from "@/components/ui/button";
import { useState } from "react";
import { locale } from "../../i18n";
import { collectionPath, request, type Collection } from "../api";
import { useLoad } from "../load";
import { Pending, Problems } from "../ui";
import { m } from "./messages";

// Spec: F-CONT-09: every version of the fields, and the way back to one of them.

type Version = { version: number; created_at: string };

export function History({
  collection,
  onSaved,
}: {
  collection: Collection;
  onSaved: (c: Collection) => void;
}) {
  const path = `${collectionPath(collection.handle)}/schema`;
  const load = useLoad(`${path}/${collection.schema_version}`, () =>
    request<{ revisions: Version[] }>("GET", `${path}/revisions`).then((body) => body.revisions),
  );
  const [error, setError] = useState<unknown>(null);
  const date = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" });
  const restore = (to: number) => {
    setError(null);
    request<Collection>("POST", `${path}/revert`, { based_on: collection.schema_version, to }).then(
      onSaved,
      setError,
    );
  };
  return (
    <details className="admin-fields">
      <summary>{m("history.title")}</summary>
      {!load.data ? (
        <Pending load={load} />
      ) : (
        <ul className="admin-fields-list">
          {load.data.map((v) => (
            <li key={v.version} className="admin-field-head">
              <span>
                {m("history.version", { version: v.version })}
                <span className="font-mono text-xs font-normal text-muted-foreground">
                  {date.format(new Date(v.created_at))}
                </span>
              </span>
              {v.version === collection.schema_version ? (
                <span className="font-mono text-xs font-normal text-muted-foreground">
                  {m("history.current")}
                </span>
              ) : (
                <Button variant="outline" type="button" onClick={() => restore(v.version)}>
                  {m("history.restore", { version: v.version })}
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      <Problems error={error} />
    </details>
  );
}
