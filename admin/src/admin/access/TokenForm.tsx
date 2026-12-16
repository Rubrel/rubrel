import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { request, type Collection } from "../api";
import { useLoad } from "../load";
import { m as common } from "../messages";
import { Labelled, TextField } from "../ui";
import { m } from "./messages";
import { useAction } from "./Reauth";
import { toggle } from "./grants";
import { Check } from "./RoleChoices";
import { SecretDialog } from "./Secret";

const LIFETIMES = [7, 30, 90, 365];

const DAY = 24 * 60 * 60 * 1000;

const collections = () =>
  request<{ collections: Collection[] }>("GET", "/collections").then((b) => b.collections);

// Creates a token with an expiry and a scope; the secret is shown once. With an owner, an agent's.
export function TokenForm(props: { owner?: string; onCreated: () => void; onClosed: () => void }) {
  const [form, setForm] = useState({
    name: "",
    kind: props.owner ? "agt" : "pat",
    days: 30,
    collections: [] as string[],
    readOnly: false,
    networks: "",
  });
  const [secret, setSecret] = useState("");
  const action = useAction();
  const available = useLoad("token collections", collections);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      const networks = form.networks.split(",").map((n) => n.trim());
      const made = await request<{ secret: string }>("POST", "/admin/tokens", {
        kind: form.kind,
        name: form.name,
        owner_id: props.owner,
        // Just short of the whole days, so that a year stays within a year.
        expires_at: new Date(Date.now() + form.days * DAY - 60_000).toISOString(),
        collections: form.collections,
        actions: form.readOnly ? ["read"] : [],
        networks: networks.filter(Boolean),
      });
      setSecret(made.secret);
      props.onCreated();
    });
  };
  return (
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      aria-labelledby="new-token"
    >
      <h3 id="new-token">{m("tokens.new")}</h3>
      <TextField
        label={common("common.name")}
        required
        maxLength={100}
        value={form.name}
        onValue={(name) => setForm((f) => ({ ...f, name }))}
      />
      {!props.owner && (
        <Labelled label={m("tokens.kind")}>
          {(control) => (
            <NativeSelect
              {...control}
              className="w-full"
              value={form.kind}
              onChange={(e) => setForm({ ...form, kind: e.target.value })}
            >
              <NativeSelectOption value="pat">{m("tokens.kind.pat")}</NativeSelectOption>
              <NativeSelectOption value="pub">{m("tokens.kind.pub")}</NativeSelectOption>
            </NativeSelect>
          )}
        </Labelled>
      )}
      <Labelled label={m("tokens.lifetime")}>
        {(control) => (
          <NativeSelect
            {...control}
            className="w-full"
            value={form.days}
            onChange={(e) => setForm({ ...form, days: Number(e.target.value) })}
          >
            {LIFETIMES.map((days) => (
              <NativeSelectOption key={days} value={days}>
                {m("tokens.days", { days })}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      {!!available.data?.length && (
        <fieldset className="admin-choices">
          <legend>{m("tokens.collections")}</legend>
          <p className="text-xs text-muted-foreground">{m("tokens.collections.help")}</p>
          {available.data.map((c) => (
            <Check
              key={c.handle}
              label={c.name}
              checked={form.collections.includes(c.handle)}
              onChange={(on) => setForm({ ...form, collections: toggle(form.collections, c.handle, on) })}
            />
          ))}
        </fieldset>
      )}
      <Check
        label={m("tokens.readOnly")}
        checked={form.readOnly}
        onChange={(readOnly) => setForm({ ...form, readOnly })}
      />
      <TextField
        label={m("tokens.networks")}
        help={m("tokens.networks.help")}
        value={form.networks}
        onValue={(networks) => setForm((f) => ({ ...f, networks }))}
      />
      {action.feedback}
      <Button type="submit" disabled={action.busy}>
        {m("tokens.create")}
      </Button>
      {secret && (
        <SecretDialog
          title={m("tokens.secret.title")}
          help={m("tokens.secret.help")}
          value={secret}
          onClose={() => {
            setSecret("");
            props.onClosed();
          }}
        />
      )}
    </form>
  );
}
