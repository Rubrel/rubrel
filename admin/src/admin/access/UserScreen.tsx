import { confirmAction } from "../confirm";
import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { m as common } from "../messages";
import { href } from "../router";
import { Heading, Pending, TextField } from "../ui";
import { getUser, listRoles, statusOf, userPath, type Account, type Role } from "./api";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { RoleChoices } from "./RoleChoices";
import { SecretDialog } from "./Secret";
import { SignInCredentials } from "./SignInCredentials";
import { Tokens } from "./Tokens";

export function NameForm({ user, onSaved }: { user: Account; onSaved: () => void }) {
  const [name, setName] = useState(user.name);
  const [saved, setSaved] = useState(false);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setSaved(false);
    action.run(async () => {
      await request("PATCH", userPath(user.id), { name });
      setSaved(true);
      onSaved();
    });
  };
  return (
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
    >
      <TextField
        label={common("common.name")}
        required
        maxLength={100}
        value={name}
        onValue={(value) => {
          setName(value);
          setSaved(false);
        }}
      />
      {action.feedback}
      <Button variant="outline" type="submit" disabled={action.busy}>
        {m("user.save")}
      </Button>
      <p role="status">{saved && m("user.saved")}</p>
    </form>
  );
}

function RolesForm({ user, roles, onSaved }: { user: Account; roles: Role[]; onSaved: () => void }) {
  const [chosen, setChosen] = useState(user.roles);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      await request("PUT", `${userPath(user.id)}/roles`, { roles: chosen });
      onSaved();
    });
  };
  return (
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
    >
      <RoleChoices
        roles={roles.filter((r) => r.for_agents === user.agent)}
        chosen={chosen}
        onChange={setChosen}
      />
      {action.feedback}
      <Button variant="outline" type="submit" disabled={action.busy}>
        {m("user.saveRoles")}
      </Button>
    </form>
  );
}

function Access({ user, onChanged }: { user: Account; onChanged: () => void }) {
  const [code, setCode] = useState("");
  const action = useAction();
  const setDisabled = async (disabled: boolean) => {
    if (disabled && !(await confirmAction(m("user.disable.confirm", { name: user.name })))) return;
    action.run(async () => {
      await request("POST", `${userPath(user.id)}/${disabled ? "disable" : "enable"}`);
      onChanged();
    });
  };
  const newCode = () =>
    action.run(async () => {
      setCode((await request<{ code: string }>("POST", `${userPath(user.id)}/code`)).code);
      onChanged();
    });
  return (
    <>
      <div className="flex flex-wrap gap-2">
        {!user.agent && !user.disabled_at && (
          <Button variant="outline" type="button" onClick={newCode}>
            {m("user.code")}
          </Button>
        )}
        <Button variant="outline" type="button" onClick={() => setDisabled(!user.disabled_at)}>
          {m(user.disabled_at ? "user.enable" : "user.disable")}
        </Button>
      </div>
      {action.feedback}
      {code && (
        <SecretDialog
          title={m("users.code.title")}
          help={m("users.code.help")}
          value={code}
          onClose={() => setCode("")}
        />
      )}
    </>
  );
}

export default function UserScreen({ id, self }: { id: string; self: string }) {
  const user = useLoad(`user ${id}`, () => getUser(id));
  const roles = useLoad("roles", listRoles);
  const [version, setVersion] = useState(0);
  const reload = () =>
    getUser(id)
      .then(user.set)
      .then(() => setVersion((v) => v + 1));
  return (
    <>
      <a href={href.access("users")}>{m("user.back")}</a>
      <Heading>{user.data?.name ?? m("users.title")}</Heading>
      {!user.data || !roles.data ? (
        user.data ? (
          <Pending load={roles} />
        ) : (
          <Pending load={user} />
        )
      ) : (
        <>
          <p>
            <span className="font-mono text-xs font-normal text-muted-foreground">{user.data.email}</span>{" "}
            {statusOf(user.data)}
          </p>
          <NameForm user={user.data} onSaved={reload} />
          {/* Nobody changes their own roles or disables their own account. */}
          {id !== self && (
            <>
              <RolesForm user={user.data} roles={roles.data} onSaved={reload} />
              <Access user={user.data} onChanged={reload} />
            </>
          )}
          <Tokens key={`t${version}`} user={id} agent={user.data.agent} own={id === self} />
          {!user.data.agent && <SignInCredentials key={`s${version}`} user={id} own={id === self} />}
        </>
      )}
    </>
  );
}
