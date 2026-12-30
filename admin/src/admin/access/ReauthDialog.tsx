import { AdminDialog } from "../modal";
import { Button } from "@/components/ui/button";
import { useEffect, useState, type FormEvent } from "react";
import { request } from "../api";
import { m as common } from "../messages";
import { Problems, TextField } from "../ui";
import { m } from "./messages";
import { confirmWithPasskey, enabled } from "./passkey";

// F-USR-02: a sensitive action may ask who you are again; once confirmed, it is run again.
export function ReauthDialog(props: { onConfirmed: () => void; onCancel: () => void }) {
  const [token, setToken] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [passkeys, setPasskeys] = useState(false);
  useEffect(() => {
    void enabled().then(setPasskeys, () => setPasskeys(false));
  }, []);
  const passkey = () => {
    setError(null);
    confirmWithPasskey().then(props.onConfirmed, setError);
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    const given = token.trim();
    // An account with an authenticator app confirms with a code, or a recovery code; others with a token.
    const code = /^(\d[\d ]*|rbi_.*)$/.test(given);
    const answer = code
      ? request("POST", "/admin/reauth/code", { code: given })
      : request("POST", "/admin/reauth", { token: given });
    answer.then(props.onConfirmed, setError);
  };
  return (
    <AdminDialog title={m("reauth.title")} onClose={props.onCancel}>
      <form
        onSubmit={submit}
        className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      >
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
        <div className="flex flex-wrap gap-2">
          <Button type="submit">{m("reauth.submit")}</Button>
          {passkeys && (
            <Button variant="outline" type="button" onClick={passkey}>
              {m("reauth.passkey")}
            </Button>
          )}
          <Button variant="outline" type="button" onClick={props.onCancel}>
            {common("common.cancel")}
          </Button>
        </div>
      </form>
    </AdminDialog>
  );
}
