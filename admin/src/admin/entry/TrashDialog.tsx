import { useEffect, useRef, useState } from "react";
import { collectionPath, request } from "../api";
import { useLoad } from "../load";
import { href } from "../router";
import { Pending, Problems } from "../ui";
import { m } from "./messages";

// Spec: F-CONT-08: where an entry is used is shown before it goes to the trash.

type Usage = {
  entries: { collection: string; id: string; slug: string; title?: string }[];
  others: number;
};

type Props = {
  collection: string;
  entry: { id: string; name: string };
  onClose: (deleted: boolean) => void;
};

export default function TrashDialog({ collection, entry, onClose }: Props) {
  const path = `${collectionPath(collection)}/entries/${encodeURIComponent(entry.id)}`;
  const load = useLoad(path, () => request<Usage>("GET", `${path}/references`));
  const dialog = useRef<HTMLDialogElement>(null);
  const [error, setError] = useState<unknown>(null);
  useEffect(() => dialog.current?.showModal(), []);
  const usage = load.data;
  const count = usage ? usage.entries.length + usage.others : 0;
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
          <ul>
            {usage.entries.map((used) => (
              <li key={used.id}>
                <a href={href.entry(used.collection, used.id)}>{used.title || used.slug}</a>
              </li>
            ))}
          </ul>
          {usage.others > 0 && <p>{m("trash.others", { count: usage.others })}</p>}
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
