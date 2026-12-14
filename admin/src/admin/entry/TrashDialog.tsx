import { useEffect, useRef, useState } from "react";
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
  const dialog = useRef<HTMLDialogElement>(null);
  const [error, setError] = useState<unknown>(null);
  useEffect(() => dialog.current?.showModal(), []);
  const usage = load.data;
  const count = usage ? countOf(usage) : 0;
  const trash = () => {
    setError(null);
    request("DELETE", count > 0 ? `${path}?confirm=references` : path).then(() => onClose(true), setError);
  };
  return (
    <dialog
      ref={dialog}
      className="admin-dialog"
      aria-labelledby="admin-trash-title"
      onCancel={() => onClose(false)}
    >
      <h2 id="admin-trash-title">{m("trash.title", { entry: entry.name })}</h2>
      {!usage ? (
        <Pending load={load} />
      ) : (
        <>
          <p>{count > 0 ? m("trash.used", { count }) : m("trash.unused")}</p>
          <Referrers usage={usage} />
        </>
      )}
      <Problems error={error} />
      <div className="admin-new-entry">
        <button type="button" className="admin-button" onClick={() => onClose(false)}>
          {m("trash.cancel")}
        </button>
        {usage && (
          <button type="button" className="admin-button admin-primary" onClick={trash}>
            {count > 0 ? m("trash.anyway") : m("trash.confirm")}
          </button>
        )}
      </div>
    </dialog>
  );
}
