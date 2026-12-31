import { confirmAction } from "../confirm";
import { Table, TableHeader, TableRow, TableHead, TableCell, TableBody } from "@/components/ui/table";
import { useState } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Pending, EmptyState, TableCard } from "../ui";
import { dateTime, userPath, type Token } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RowButton } from "./RoleChoices";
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
  const revoke = async (t: Token) => {
    if (!(await confirmAction(m("tokens.revoke.confirm", { name: t.name })))) return;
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
        <EmptyState>{m("tokens.empty")}</EmptyState>
      ) : (
        <TableCard tabIndex={0} role="group" aria-labelledby="tokens-title">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{m("tokens.prefix")}</TableHead>
                <TableHead scope="col">{m("tokens.expires")}</TableHead>
                <TableHead scope="col">{m("tokens.lastUsed")}</TableHead>
                <TableCell />
              </TableRow>
            </TableHeader>
            <TableBody>
              {load.data.map((t) => (
                <TableRow key={t.id}>
                  <TableHead scope="row">
                    {t.name}
                    <span className="font-mono text-xs font-normal text-muted-foreground">{t.prefix}…</span>
                  </TableHead>
                  <TableCell>{stateOf(t)}</TableCell>
                  <TableCell>{t.last_used_at ? dateTime(t.last_used_at) : m("tokens.never")}</TableCell>
                  <TableCell>
                    {!t.revoked_at && (
                      <RowButton
                        label={m("tokens.revoke.label", { name: t.name })}
                        onClick={() => revoke(t)}
                        text={m("tokens.revoke")}
                      />
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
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
