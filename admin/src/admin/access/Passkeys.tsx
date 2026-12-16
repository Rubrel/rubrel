import { confirmAction } from "../confirm";
import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { m as common } from "../messages";
import { Pending, TextField, EmptyState } from "../ui";
import { dateTime, userPath } from "./api";
import { m } from "./messages";
import { addPasskey, enabled } from "./passkey";
import { useAction } from "./Reauth";
import { RowButton } from "./RowButton";
import { SecretDialog } from "./Secret";

type Passkey = { id: string; name: string; created_at: string; last_used_at: string | null };

// One's own passkeys are added here, with their recovery codes; another account's are only removed.
function Add({ onAdded, renewable }: { onAdded: () => void; renewable: boolean }) {
  const [name, setName] = useState("");
  const [codes, setCodes] = useState<string[]>([]);
  const action = useAction();
  const show = (made: { recovery_codes: string[] }) => setCodes(made.recovery_codes);
  const add = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      show(await addPasskey(name));
      setName("");
      onAdded();
    });
  };
  const renew = () => action.run(async () => show(await request("POST", "/admin/recovery-codes", {})));
  return (
    <form
      onSubmit={add}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      aria-labelledby="new-passkey"
    >
      <h3 id="new-passkey">{m("passkeys.new")}</h3>
      <TextField
        label={common("common.name")}
        help={m("passkeys.name.help")}
        required
        maxLength={100}
        value={name}
        onValue={setName}
      />
      {action.feedback}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={action.busy}>
          {m("passkeys.add")}
        </Button>
        {renewable && (
          <Button variant="outline" type="button" onClick={renew}>
            {m("codes.renew")}
          </Button>
        )}
      </div>
      {codes.length > 0 && (
        <SecretDialog
          title={m("codes.title")}
          help={m("codes.help")}
          value={codes.join("\n")}
          onClose={() => setCodes([])}
        />
      )}
    </form>
  );
}

export default function Passkeys({ user, own }: { user: string; own: boolean }) {
  const path = `${userPath(user)}/passkeys`;
  const fetch = () => Promise.all([request<{ passkeys: Passkey[] }>("GET", path), enabled()]);
  const load = useLoad(path, fetch);
  // In place: a reload would unmount the form, and the recovery codes it is showing with it.
  const refresh = () => void fetch().then(load.set);
  const action = useAction();
  const [list, available] = load.data ?? [];
  const remove = async (p: Passkey) => {
    if (!(await confirmAction(m("passkeys.remove.confirm", { name: p.name })))) return;
    action.run(async () => {
      await request("DELETE", `${path}/${encodeURIComponent(p.id)}`);
      refresh();
    });
  };
  return (
    <section className="admin-section" aria-labelledby="passkeys-title">
      <h2 id="passkeys-title">{m("passkeys.title")}</h2>
      {!list ? (
        <Pending load={load} />
      ) : list.passkeys.length === 0 ? (
        <EmptyState>{m("passkeys.empty")}</EmptyState>
      ) : (
        <ul className="admin-passkeys">
          {list.passkeys.map((p) => (
            <li key={p.id}>
              <span>
                {p.name}
                <span className="font-mono text-xs font-normal text-muted-foreground">
                  {p.last_used_at
                    ? m("passkeys.used", { date: dateTime(p.last_used_at) })
                    : m("passkeys.unused")}
                </span>
              </span>
              <RowButton
                label={m("passkeys.remove.label", { name: p.name })}
                text={m("passkeys.remove")}
                onClick={() => remove(p)}
              />
            </li>
          ))}
        </ul>
      )}
      {action.feedback}
      {own && available && <Add onAdded={refresh} renewable={!!list?.passkeys.length} />}
      {own && available === false && <p className="text-xs text-muted-foreground">{m("passkeys.off")}</p>}
    </section>
  );
}
