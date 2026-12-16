import { AdminDialog } from "../modal";
import { Button } from "@/components/ui/button";
import { useState } from "react";
import { entryPath, request } from "../api";
import { Pending, Problems } from "../ui";
import { m } from "./entry-messages";
import { countOf, useUsage } from "./usage";
import { Referrers } from "./UsedIn";

// Spec: F-CONT-08: where an entry is used is shown before it goes to the trash.

type Props = {
  collection: string;
  entry: { id: string; name: string };
  onClose: (deleted: boolean) => void;
};

export default function TrashDialog({ collection, entry, onClose }: Props) {
  const path = entryPath(collection, entry.id);
  const load = useUsage(collection, entry.id);
  const [error, setError] = useState<unknown>(null);
  const usage = load.data;
  const count = usage ? countOf(usage) : 0;
  const trash = () => {
    setError(null);
    request("DELETE", count > 0 ? `${path}?confirm=references` : path).then(() => onClose(true), setError);
  };
  return (
    <AdminDialog title={m("trash.title", { entry: entry.name })} onClose={() => onClose(false)}>
      {!usage ? (
        <Pending load={load} />
      ) : (
        <>
          <p>{count > 0 ? m("trash.used", { count }) : m("trash.unused")}</p>
          <Referrers usage={usage} />
        </>
      )}
      <Problems error={error} />
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" type="button" onClick={() => onClose(false)}>
          {m("trash.cancel")}
        </Button>
        {usage && (
          <Button type="button" variant="destructive" onClick={trash}>
            {count > 0 ? m("trash.anyway") : m("trash.confirm")}
          </Button>
        )}
      </div>
    </AdminDialog>
  );
}
