import { confirmAction } from "../confirm";
import { Button } from "@/components/ui/button";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Heading, Pending, TextField, EmptyState, TableCard } from "../ui";
import { dateTime } from "../access/api";
import { Check } from "../access/RoleChoices";
import { useAction } from "../access/Reauth";
import { RowButton } from "../access/RowButton";
import { SecretDialog } from "../access/Secret";
import { toggle } from "../access/grants";
import { m } from "./messages";

type Webhook = {
  id: string;
  name: string;
  url: string;
  events: string[];
  collections: string[];
  enabled: boolean;
  secret_prefix: string;
};

type Delivery = {
  id: string;
  event: string;
  status: "pending" | "delivered" | "failed";
  attempts: number;
  response_status: number;
  error: string;
  created_at: string;
};

type Listing = { webhooks: Webhook[]; events: string[]; ready: boolean };

const path = (id: string) => `/admin/webhooks/${encodeURIComponent(id)}`;

const BLANK = { id: "", name: "", url: "", events: [] as string[], collections: "", enabled: true };

type Form = typeof BLANK;

function formOf(w: Webhook): Form {
  return { ...w, collections: w.collections.join(", ") };
}

// One form makes or changes a webhook; a new webhook's secret is shown once.
function WebhookForm(props: {
  form: Form;
  events: string[];
  onDone: () => void;
  onSecret: (s: string) => void;
}) {
  const [form, setForm] = useState(props.form);
  const action = useAction();
  const set = (change: Partial<Form>) => setForm((f) => ({ ...f, ...change }));
  const submit = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      const body = {
        name: form.name,
        url: form.url,
        events: form.events,
        enabled: form.enabled,
        collections: form.collections
          .split(",")
          .map((c) => c.trim())
          .filter(Boolean),
      };
      if (form.id) await request("PUT", path(form.id), body);
      else props.onSecret((await request<{ secret: string }>("POST", "/admin/webhooks", body)).secret);
      props.onDone();
    });
  };
  return (
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      aria-labelledby="webhook-form"
    >
      <h2 id="webhook-form">{form.id ? m("webhooks.edit") : m("webhooks.new")}</h2>
      <TextField
        label={m("webhooks.name")}
        required
        maxLength={100}
        value={form.name}
        onValue={(name) => set({ name })}
      />
      <TextField
        label={m("webhooks.url")}
        help={m("webhooks.url.help")}
        type="url"
        required
        value={form.url}
        onValue={(url) => set({ url })}
      />
      <fieldset className="admin-choices">
        <legend>{m("webhooks.events")}</legend>
        <p className="text-xs text-muted-foreground">{m("webhooks.events.help")}</p>
        {props.events.map((e) => (
          <Check
            key={e}
            label={e}
            checked={form.events.includes(e)}
            onChange={(on) => set({ events: toggle(form.events, e, on) })}
          />
        ))}
      </fieldset>
      <TextField
        label={m("webhooks.collections")}
        help={m("webhooks.collections.help")}
        value={form.collections}
        onValue={(collections) => set({ collections })}
      />
      <Check label={m("webhooks.enabled")} checked={form.enabled} onChange={(enabled) => set({ enabled })} />
      {action.feedback}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={action.busy}>
          {form.id ? m("webhooks.save") : m("webhooks.create")}
        </Button>
        <Button variant="outline" type="button" onClick={props.onDone}>
          {m("webhooks.cancel")}
        </Button>
      </div>
    </form>
  );
}

function Log({ webhook }: { webhook: Webhook }) {
  const load = useLoad(`webhook log ${webhook.id}`, () =>
    request<{ deliveries: Delivery[] }>("GET", `${path(webhook.id)}/deliveries`).then((b) => b.deliveries),
  );
  const state = (d: Delivery) => m(`webhooks.state.${d.status}`, { n: d.attempts });
  return (
    <section className="admin-section" aria-labelledby="webhook-log">
      <h2 id="webhook-log">{m("webhooks.log.title", { name: webhook.name })}</h2>
      {!load.data ? (
        <Pending load={load} />
      ) : load.data.length === 0 ? (
        <EmptyState>{m("webhooks.log.empty")}</EmptyState>
      ) : (
        <TableCard tabIndex={0} role="group" aria-labelledby="webhook-log">
          <Table>
            <TableHeader>
              <TableRow>
                {(["when", "event", "state", "answer"] as const).map((c) => (
                  <TableHead key={c} scope="col">
                    {m(`webhooks.log.${c}`)}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {load.data.map((d) => (
                <TableRow key={d.id}>
                  <TableCell>{dateTime(d.created_at)}</TableCell>
                  <TableCell>
                    <span className="font-mono text-xs font-normal text-muted-foreground">{d.event}</span>
                  </TableCell>
                  <TableCell>{state(d)}</TableCell>
                  <TableCell>
                    {d.response_status ? `${d.response_status} ` : ""}
                    {d.error}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableCard>
      )}
    </section>
  );
}

// ADR 0077: the receivers of signed events, their secrets and the log of what was sent.
export default function WebhooksScreen() {
  const load = useLoad("webhooks", () => request<Listing>("GET", "/admin/webhooks"));
  const [editing, setEditing] = useState<Form | null>(null);
  const [logOf, setLogOf] = useState<Webhook | null>(null);
  const [secret, setSecret] = useState("");
  const [told, setTold] = useState(false);
  const action = useAction();
  const act = async (confirm: string | null, run: () => Promise<unknown>) => {
    if (confirm && !(await confirmAction(confirm))) return;
    setTold(false);
    action.run(async () => {
      await run();
      load.reload();
    });
  };
  const list = load.data;
  return (
    <>
      <Heading>{m("webhooks.title")}</Heading>
      <p>{m("webhooks.intro")}</p>
      {!list ? (
        <Pending load={load} />
      ) : (
        <>
          {!list.ready && <p role="status">{m("webhooks.off")}</p>}
          {list.webhooks.length === 0 ? (
            <EmptyState>{m("webhooks.empty")}</EmptyState>
          ) : (
            <TableCard tabIndex={0} role="group" aria-label={m("webhooks.title")}>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">{m("webhooks.name")}</TableHead>
                    <TableHead scope="col">{m("webhooks.events")}</TableHead>
                    <TableHead scope="col">{m("webhooks.status")}</TableHead>
                    <TableHead scope="col">
                      <span className="sr-only">{m("webhooks.actions")}</span>
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {list.webhooks.map((w) => (
                    <TableRow key={w.id}>
                      <TableHead scope="row">
                        {w.name}
                        <div className="font-mono text-xs font-normal text-muted-foreground">{w.url}</div>
                      </TableHead>
                      <TableCell>
                        <span className="font-mono text-xs font-normal text-muted-foreground">
                          {w.events.join(", ")}
                        </span>
                      </TableCell>
                      <TableCell>{w.enabled ? m("webhooks.status.on") : m("webhooks.status.off")}</TableCell>
                      <TableCell>
                        <div className="flex flex-wrap gap-2">
                          <RowButton
                            text={m("webhooks.change")}
                            label={m("webhooks.edit.label", { name: w.name })}
                            onClick={() => setEditing(formOf(w))}
                          />
                          <RowButton
                            text={m("webhooks.log")}
                            label={m("webhooks.log.label", { name: w.name })}
                            onClick={() => setLogOf(w)}
                          />
                          <RowButton
                            text={m("webhooks.test")}
                            label={m("webhooks.test.label", { name: w.name })}
                            onClick={() =>
                              act(null, () => request("POST", `${path(w.id)}/test`).then(() => setTold(true)))
                            }
                          />
                          {list.ready && (
                            <RowButton
                              text={m("webhooks.rotate")}
                              label={m("webhooks.rotate.label", { name: w.name })}
                              onClick={() =>
                                act(m("webhooks.rotate.confirm", { name: w.name }), () =>
                                  request<{ secret: string }>("POST", `${path(w.id)}/secret`).then((b) =>
                                    setSecret(b.secret),
                                  ),
                                )
                              }
                            />
                          )}
                          <RowButton
                            text={m("webhooks.delete")}
                            label={m("webhooks.delete.label", { name: w.name })}
                            onClick={() =>
                              act(m("webhooks.delete.confirm", { name: w.name }), () =>
                                request("DELETE", path(w.id)),
                              )
                            }
                          />
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </TableCard>
          )}
          <p role="status">{told && m("webhooks.tested")}</p>
          {action.feedback}
          {editing ? (
            <WebhookForm
              key={editing.id}
              form={editing}
              events={list.events}
              onSecret={setSecret}
              onDone={() => {
                setEditing(null);
                load.reload();
              }}
            />
          ) : (
            list.ready && (
              <Button type="button" onClick={() => setEditing(BLANK)}>
                {m("webhooks.new")}
              </Button>
            )
          )}
          {logOf && <Log key={logOf.id} webhook={logOf} />}
        </>
      )}
      {secret && (
        <SecretDialog
          title={m("webhooks.secret.title")}
          help={m("webhooks.secret.help")}
          value={secret}
          onClose={() => setSecret("")}
        />
      )}
    </>
  );
}
