import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { buttonVariants } from "@/components/ui/button-variants";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { m as common } from "../messages";
import { href } from "../router";
import { Heading, Labelled, Pending, TextField, TableCard } from "../ui";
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
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      aria-labelledby="add-account"
    >
      <h2 id="add-account">{m("users.invite")}</h2>
      <Labelled label={m("users.kind")} help={m("users.kind.help")}>
        {(control) => (
          <NativeSelect
            {...control}
            className="w-full"
            value={form.agent ? "agent" : "person"}
            onChange={(e) => setForm({ ...form, agent: e.target.value === "agent", roles: [] })}
          >
            <NativeSelectOption value="person">{m("users.kind.person")}</NativeSelectOption>
            <NativeSelectOption value="agent">{m("users.kind.agent")}</NativeSelectOption>
          </NativeSelect>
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
      <Button type="submit" disabled={action.busy}>
        {m("users.invite.submit")}
      </Button>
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
      <div className="flex w-full flex-wrap items-center justify-between gap-x-4 gap-y-3">
        <Heading>{m("users.title")}</Heading>
        <a href={href.access("roles")} className={buttonVariants({ variant: "outline" })}>
          {m("users.roles")}
        </a>
      </div>
      {!users.data ? (
        <Pending load={users} />
      ) : (
        <TableCard tabIndex={0} role="group" aria-label={m("users.title")}>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">{common("common.name")}</TableHead>
                <TableHead scope="col">{m("users.roles.legend")}</TableHead>
                <TableHead scope="col">{m("users.status")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {users.data.map((a) => (
                <TableRow key={a.id}>
                  <TableHead scope="row">
                    <a href={href.access("users", a.id)}>{a.name}</a>
                    <span className="font-mono text-xs font-normal text-muted-foreground">{a.email}</span>
                  </TableHead>
                  <TableCell>{a.roles.map((r) => names.get(r) ?? r).join(", ")}</TableCell>
                  <TableCell>{statusOf(a)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
      {roles.data && <AddAccount roles={roles.data} onAdded={users.reload} />}
    </>
  );
}
