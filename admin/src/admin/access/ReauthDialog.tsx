import { useEffect, useRef, useState, type FormEvent } from "react";
import { request } from "../api";
import { m as common } from "../messages";
import { Problems, TextField } from "../ui";
import { m } from "./messages";
import { confirmWithPasskey, enabled } from "./passkey";

// F-USR-02: a sensitive action may ask who you are again; once confirmed, it is run again.
export function ReauthDialog(props: { onConfirmed: () => void; onCancel: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [token, setToken] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [passkeys, setPasskeys] = useState(false);
  useEffect(() => {
    dialog.current?.showModal();
    void enabled().then(setPasskeys, () => setPasskeys(false));
  }, []);
  const passkey = () => {
    setError(null);
    confirmWithPasskey().then(props.onConfirmed, setError);
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    request("POST", "/admin/reauth", { token: token.trim() }).then(props.onConfirmed, setError);
  };
  return (
    <dialog ref={dialog} className="admin-dialog" aria-labelledby="admin-reauth" onClose={props.onCancel}>
      <h2 id="admin-reauth">{m("reauth.title")}</h2>
      <form onSubmit={submit} className="admin-form">
        <TextField
          label={m("reauth.token")}
          help={m("reauth.help")}
          type="password"
          autoComplete="off"
          required
          autoFocus
          value={token}
          onValue={setToken}
        />
        <Problems error={error} />
        <div className="admin-actions">
          <button type="submit" className="admin-button admin-primary">
            {m("reauth.submit")}
          </button>
          {passkeys && (
            <button type="button" className="admin-button" onClick={passkey}>
              {m("reauth.passkey")}
            </button>
          )}
          <button type="button" className="admin-button" onClick={props.onCancel}>
            {common("common.cancel")}
          </button>
        </div>
      </form>
    </dialog>
  );
}
