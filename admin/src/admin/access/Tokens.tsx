import { useState } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Pending } from "../ui";
import { dateTime, userPath, type Token } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RowButton } from "./RowButton";
import { TokenForm } from "./TokenForm";

function stateOf(t: Token) {
  if (t.revoked_at) return m("tokens.revoked");
  if (t.expires_at && new Date(t.expires_at) <= new Date()) return m("tokens.expired");
  return t.expires_at ? dateTime(t.expires_at) : m("tokens.never");
}

export function Tokens({ user, agent, own }: { user: string; agent?: boolean; own: boolean }) {
  const path = `${userPath(user)}/tokens`;
  const load = useLoad(path, () => request<{ tokens: Token[] }>("GET", path).then((b) => b.tokens));
  // A new key empties the form and the loaded list is refreshed after a creation.
  const [created, setCreated] = useState(0);
  const action = useAction();
  const revoke = (t: Token) => {
    if (!window.confirm(m("tokens.revoke.confirm", { name: t.name }))) return;
    action.run(async () => {
      await request("DELETE", `/admin/tokens/${encodeURIComponent(t.id)}`);
      load.reload();
    });
  };
  return (
    <section className="admin-section" aria-labelledby="tokens-title">
      <h2 id="tokens-title">{m("tokens.title")}</h2>
      {!load.data ? (
        <Pending load={load} />
      ) : load.data.length === 0 ? (
        <p className="admin-empty">{m("tokens.empty")}</p>
      ) : (
        <div className="admin-table-scroll" tabIndex={0} role="group" aria-labelledby="tokens-title">
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">{m("tokens.prefix")}</th>
                <th scope="col">{m("tokens.expires")}</th>
                <th scope="col">{m("tokens.lastUsed")}</th>
                <td />
              </tr>
            </thead>
            <tbody>
              {load.data.map((t) => (
                <tr key={t.id}>
                  <th scope="row">
                    {t.name}
                    <span className="admin-data">{t.prefix}…</span>
                  </th>
                  <td>{stateOf(t)}</td>
                  <td>{t.last_used_at ? dateTime(t.last_used_at) : m("tokens.never")}</td>
                  <td>
                    {!t.revoked_at && (
                      <RowButton
                        label={m("tokens.revoke.label", { name: t.name })}
                        onClick={() => revoke(t)}
                        text={m("tokens.revoke")}
                      />
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {action.feedback}
      {/* One creates one's own tokens and those of agents, never another person's. */}
      {(own || agent) && (
        <TokenForm
          key={created}
          owner={agent ? user : undefined}
          onCreated={load.reload}
          onClosed={() => setCreated((n) => n + 1)}
        />
      )}
    </section>
  );
}
