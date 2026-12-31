import { confirmAction } from "../confirm";
import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { request, type Collection } from "../api";
import { m as common } from "../messages";
import { go, href } from "../router";
import { TextField } from "../ui";
import { rolePath, type Role } from "./api";
import { fieldRulesFrom, grantsFrom, rulesOf, scopesOf } from "./grants";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { Check } from "./RoleChoices";
import { Permissions } from "./RoleGrid";

const EMPTY = { handle: "", name: "", for_agents: false, version: 0, grants: [], field_rules: [] };

export default function RoleForm({ role, collections }: { role?: Role; collections: Collection[] }) {
  const start = role ?? EMPTY;
  const { handle, name, for_agents } = start;
  const [form, setForm] = useState({
    handle,
    name,
    for_agents,
    scopes: scopesOf(start.grants),
    rules: rulesOf(start.field_rules),
  });
  const [version, setVersion] = useState(start.version);
  const [saved, setSaved] = useState(false);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setSaved(false);
    const { scopes, rules, ...own } = form;
    const body = { ...own, version, grants: grantsFrom(scopes), field_rules: fieldRulesFrom(rules) };
    action.run(async () => {
      if (!role) {
        await request("POST", "/admin/roles", body);
        go(href.access("roles", form.handle));
        return;
      }
      setVersion((await request<Role>("PUT", rolePath(role.handle), body)).version);
      setSaved(true);
    });
  };
  const remove = async () => {
    if (!role || !(await confirmAction(m("roles.delete.confirm", { name: role.name })))) return;
    action.run(async () => {
      await request("DELETE", rolePath(role.handle));
      go(href.access("roles"));
    });
  };
  return (
    <form onSubmit={submit} className="admin-wide-form">
      <TextField
        label={common("common.name")}
        required
        maxLength={100}
        value={form.name}
        onValue={(name) => setForm((f) => ({ ...f, name }))}
      />
      {!role && (
        <>
          <TextField
            label={m("roles.handle")}
            help={m("roles.handle.help")}
            required
            pattern="[a-z][a-z0-9_]*"
            value={form.handle}
            onValue={(handle) => setForm((f) => ({ ...f, handle }))}
          />
          <Check
            label={m("roles.forAgents")}
            checked={form.for_agents}
            onChange={(for_agents) => setForm({ ...form, for_agents, scopes: {} })}
          />
        </>
      )}
      <Permissions
        collections={collections}
        forAgents={form.for_agents}
        scopes={form.scopes}
        onScopes={(scopes) => setForm((f) => ({ ...f, scopes }))}
        rules={form.rules}
        onRules={(rules) => setForm((f) => ({ ...f, rules }))}
      />
      {action.feedback}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={action.busy}>
          {m("roles.save")}
        </Button>
        {role && !role.default && (
          <Button variant="outline" type="button" onClick={remove}>
            {m("roles.delete")}
          </Button>
        )}
      </div>
      <p role="status">{saved && m("user.saved")}</p>
    </form>
  );
}
