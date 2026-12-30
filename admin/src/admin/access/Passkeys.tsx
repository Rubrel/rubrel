import { confirmAction } from "../confirm";
import { useState } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Pending, EmptyState } from "../ui";
import { CodesDialog } from "../factor/CodesDialog";
import { AddPasskey } from "./AddPasskey";
import { dateTime, userPath } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RowButton } from "./RoleChoices";

type Passkey = { id: string; name: string; created_at: string; last_used_at: string | null };

// One's own passkeys are added here; another account's are only removed.
export default function Passkeys({ user, own }: { user: string; own: boolean }) {
  const path = `${userPath(user)}/passkeys`;
  const fetch = () => request<{ passkeys: Passkey[] }>("GET", path);
  const load = useLoad(path, fetch);
  const refresh = () => void fetch().then(load.set);
  const action = useAction();
  const [codes, setCodes] = useState<string[]>([]);
  const list = load.data;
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
      {own && (
        <AddPasskey
          onAdded={(made) => {
            setCodes(made);
            refresh();
          }}
        />
      )}
      <CodesDialog codes={codes} onClose={() => setCodes([])} />
    </section>
  );
}
