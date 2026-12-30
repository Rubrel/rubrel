import { Button } from "@/components/ui/button";
import { useEffect, useEffectEvent } from "react";
import { dateTime, userPath } from "../access/api";
import { methods } from "../access/passkey";
import { useAction } from "../access/Reauth";
import { RowButton } from "../access/RoleChoices";
import { request } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { w } from "./sso-words";
import { arrive, depart } from "./trip";

type Identity = { id: string; issuer: string; email: string; last_used_at: string | null };

const details = ({ issuer, last_used_at: used }: Identity) => {
  const { host } = new URL(issuer);
  return used ? w("own.used", { host, date: dateTime(used) }) : w("own.unused", { host });
};

// The accounts of the sign-in provider that open this one. One's own is linked here; another's is only
// removed. Nothing shows without a provider, unless a link is left to remove.
export default function SsoSection({ user, own }: { user: string; own: boolean }) {
  const path = `${userPath(user)}/identities`;
  const fetch = () => Promise.all([request<{ identities: Identity[] }>("GET", path), methods()]);
  const load = useLoad(path, fetch);
  const action = useAction();
  const back = useEffectEvent(() => {
    const arrival = own && arrive("link.");
    if (arrival) action.run(() => arrival.finally(async () => load.set(await fetch())));
  });
  useEffect(() => back(), []);
  if (!load.data) return null;
  const [{ identities }, { sso: name }] = load.data;
  const canLink = own && name !== "" && identities.length === 0;
  if (!canLink && identities.length === 0) return null;
  const unlink = async (i: Identity) => {
    if (!(await confirmAction(w("own.unlink.confirm", { name: i.email || details(i) })))) return;
    action.run(async () => {
      await request("DELETE", `${path}/${encodeURIComponent(i.id)}`);
      load.set(await fetch());
    });
  };
  return (
    <section className="admin-section" aria-labelledby="sso-title">
      <h2 id="sso-title">{w("own.title")}</h2>
      <p>{canLink ? w("own.none", { name }) : own && w("own.help")}</p>
      {identities.length > 0 && (
        <ul className="admin-passkeys">
          {identities.map((i) => (
            <li key={i.id}>
              <span>
                {i.email || w("own.nameless")}
                <span className="block font-mono text-xs font-normal text-muted-foreground">
                  {details(i)}
                </span>
              </span>
              <RowButton
                label={w("own.unlink.label", { name: i.email || details(i) })}
                text={w("own.unlink")}
                onClick={() => unlink(i)}
              />
            </li>
          ))}
        </ul>
      )}
      {action.feedback}
      {canLink && (
        <Button
          variant="outline"
          type="button"
          disabled={action.busy}
          onClick={() => action.run(() => depart("link."))}
        >
          {w("own.link", { name })}
        </Button>
      )}
    </section>
  );
}
