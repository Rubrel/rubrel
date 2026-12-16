import { useEffect, useRef, useState } from "react";
import { m } from "./messages";

// A token or a sign-in code, shown once: it stays in this dialog's state and nowhere else.
export function SecretDialog(props: { title: string; help: string; value: string; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [copied, setCopied] = useState(false);
  useEffect(() => dialog.current?.showModal(), []);
  return (
    <dialog ref={dialog} className="admin-dialog" aria-labelledby="admin-secret" onClose={props.onClose}>
      <h2 id="admin-secret">{props.title}</h2>
      <p>{props.help}</p>
      <code className="admin-secret">{props.value}</code>
      <div className="admin-actions">
        <button
          type="button"
          className="admin-button"
          onClick={() => void navigator.clipboard.writeText(props.value).then(() => setCopied(true))}
        >
          {m("secret.copy")}
        </button>
        <button type="button" className="admin-button admin-primary" onClick={props.onClose}>
          {m("secret.done")}
        </button>
      </div>
      <p role="status">{copied && m("secret.copied")}</p>
    </dialog>
  );
}
