import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { dateTime, userPath } from "../access/api";
import { methods } from "../access/passkey";
import { useAction } from "../access/Reauth";
import { request } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { TextField } from "../ui";
import { w } from "./password-words";

function Choose({ onChosen }: { onChosen: () => void }) {
  const [password, setPassword] = useState("");
  const [saved, setSaved] = useState(false);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setSaved(false);
    action.run(async () => {
      await request("PUT", "/admin/password", { password });
      setPassword("");
      setSaved(true);
      onChosen();
    });
  };
  return (
    <form
      onSubmit={submit}
      aria-label={w("own.set")}
      className="flex w-full max-w-md flex-col items-start gap-4 rounded-md border bg-card p-5 [&>div]:w-full"
    >
      <TextField
        label={w("new.password")}
        help={w("new.help")}
        type="password"
        autoComplete="new-password"
        minLength={12}
        required
        value={password}
        onValue={setPassword}
      />
      <p className="text-xs text-muted-foreground">{w("own.set.help")}</p>
      {action.feedback}
      <Button type="submit" disabled={action.busy}>
        {w("own.set")}
      </Button>
      <p role="status">{saved && w("own.saved")}</p>
    </form>
  );
}

// The password of an account. One's own is chosen here; another account's is only removed. Nothing shows on
// a site without passwords, unless one is left to remove.
export function PasswordSection({ user, own }: { user: string; own: boolean }) {
  const path = `${userPath(user)}/password`;
  const fetch = () => Promise.all([request<{ since: string | null }>("GET", path), methods()]);
  const load = useLoad(path, fetch);
  const refresh = () => void fetch().then(load.set);
  const action = useAction();
  if (!load.data) return null;
  const [{ since }, { passwords }] = load.data;
  if (!since && !passwords) return null;
  const remove = async () => {
    if (!(await confirmAction(w("own.remove.confirm")))) return;
    action.run(async () => {
      await request("DELETE", path);
      refresh();
    });
  };
  return (
    <section className="admin-section" aria-labelledby="password-title">
      <h2 id="password-title">{w("own.title")}</h2>
      <p>
        {since ? w("own.since", { date: dateTime(since) }) : w("own.none")} {!passwords && w("own.off")}
      </p>
      {own && passwords && <Choose onChosen={refresh} />}
      {action.feedback}
      {since && (
        <Button variant="outline" type="button" onClick={remove}>
          {w("own.remove")}
        </Button>
      )}
    </section>
  );
}
