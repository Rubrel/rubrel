import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { m as common } from "../messages";
import { href } from "../router";
import { Heading, Labelled, Pending, TextField } from "../ui";
import { listRoles, listUsers, statusOf, type Role } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RoleChoices } from "./RoleChoices";
import { SecretDialog } from "./Secret";

function AddAccount({ roles, onAdded }: { roles: Role[]; onAdded: () => void }) {
  const [form, setForm] = useState({ name: "", email: "", agent: false, roles: [] as string[] });
  const [code, setCode] = useState("");
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      const added = await request<{ code?: string }>("POST", "/admin/users", form);
      setForm({ name: "", email: "", agent: form.agent, roles: [] });
      setCode(added.code ?? "");
      onAdded();
    });
  };
  return (
    <form onSubmit={submit} className="admin-form" aria-labelledby="add-account">
      <h2 id="add-account">{m("users.invite")}</h2>
      <Labelled label={m("users.kind")} help={m("users.kind.help")}>
        {(control) => (
          <select
            {...control}
            className="admin-input"
            value={form.agent ? "agent" : "person"}
            onChange={(e) => setForm({ ...form, agent: e.target.value === "agent", roles: [] })}
          >
            <option value="person">{m("users.kind.person")}</option>
            <option value="agent">{m("users.kind.agent")}</option>
          </select>
        )}
      </Labelled>
      <TextField
        label={common("common.name")}
        required
        maxLength={100}
        value={form.name}
        onValue={(name) => setForm((f) => ({ ...f, name }))}
      />
      {!form.agent && (
        <TextField
          label={m("users.email")}
          type="email"
          required
          value={form.email}
          onValue={(email) => setForm((f) => ({ ...f, email }))}
        />
      )}
      <RoleChoices
        roles={roles.filter((r) => r.for_agents === form.agent)}
        chosen={form.roles}
        onChange={(chosen) => setForm((f) => ({ ...f, roles: chosen }))}
      />
      {action.feedback}
      <button type="submit" className="admin-button admin-primary" disabled={action.busy}>
        {m("users.invite.submit")}
      </button>
      {code && (
        <SecretDialog
          title={m("users.code.title")}
          help={m("users.code.help")}
          value={code}
          onClose={() => setCode("")}
        />
      )}
    </form>
  );
}

export default function UsersScreen() {
  const users = useLoad("users", listUsers);
  const roles = useLoad("roles", listRoles);
  const names = new Map(roles.data?.map((r) => [r.handle, r.name]));
  return (
    <>
      <div className="admin-head">
        <Heading>{m("users.title")}</Heading>
        <a href={href.access("roles")} className="admin-button">
          {m("users.roles")}
        </a>
      </div>
      {!users.data ? (
        <Pending load={users} />
      ) : (
        <div className="admin-table-scroll" tabIndex={0} role="group" aria-label={m("users.title")}>
          <table className="admin-table">
            <thead>
              <tr>
                <th scope="col">{common("common.name")}</th>
                <th scope="col">{m("users.roles.legend")}</th>
                <th scope="col">{m("users.status")}</th>
              </tr>
            </thead>
            <tbody>
              {users.data.map((a) => (
                <tr key={a.id}>
                  <th scope="row">
                    <a href={href.access("users", a.id)}>{a.name}</a>
                    <span className="admin-data">{a.email}</span>
                  </th>
                  <td>{a.roles.map((r) => names.get(r) ?? r).join(", ")}</td>
                  <td>{statusOf(a)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {roles.data && <AddAccount roles={roles.data} onAdded={users.reload} />}
    </>
  );
}
