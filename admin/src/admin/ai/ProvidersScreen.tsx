import { lazy, Suspense, useState, type FormEvent, type ReactNode } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/components/ui/native-select";
import { dateTime } from "../access/api";
import { useAction } from "../access/Reauth";
import { RowButton } from "../access/RowButton";
import { request } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { EmptyState, Labelled, Loading, Pending, TextField } from "../ui";
import { p, type ProviderWord } from "./provider-words";

// Spec: F-IA-01, F-IA-05, ADR 0098, ADR 0099: where the site's AI requests go, and what an administrator
// agreed to send there. Nothing is sent before.

type Provider = {
  id: string;
  name: string;
  kind: string;
  base_url: string;
  model: string;
  key: "none" | "stored" | "environment";
  key_hint: string;
  consent: { classes: string[]; given_by: string; given_at: string } | null;
};

type Kind = { kind: string; name: string; base_url: string; model: string };

type Listing = { providers: Provider[]; kinds: Kind[]; classes: string[]; can_store_keys: boolean };

// What AI may do and what it used: only once there is a provider to do it.
const UsePanel = lazy(() => import("./UsePanel"));

const ROOT = "/admin/ai/providers";
const path = (provider: Provider, part = "") => `${ROOT}/${encodeURIComponent(provider.id)}${part}`;

const className = (name: string) => p(`class.${name}` as ProviderWord);

// A form of this screen: its write, its errors and its way out.
function Form(props: {
  title: string;
  submit: string;
  write: () => Promise<unknown>;
  onDone: () => void;
  onCancel: () => void;
  children: ReactNode;
}) {
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    action.run(() => props.write().then(props.onDone));
  };
  return (
    <form
      onSubmit={submit}
      aria-label={props.title}
      className="flex w-full max-w-md flex-col items-start gap-4 [&>div]:w-full"
    >
      <h3 className="font-medium">{props.title}</h3>
      {props.children}
      {action.feedback}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={action.busy}>
          {props.submit}
        </Button>
        <Button variant="outline" type="button" onClick={props.onCancel}>
          {p("cancel")}
        </Button>
      </div>
    </form>
  );
}

type Closing = { onDone: () => void; onCancel: () => void };

function ProviderForm({ provider, kinds, ...closing }: { provider?: Provider; kinds: Kind[] } & Closing) {
  const [form, setForm] = useState(() => {
    const { name, kind, base_url, model } = provider ??
      kinds[0] ?? { name: "", kind: "", base_url: "", model: "" };
    return { name, kind, base_url, model };
  });
  const set = (change: Partial<typeof form>) => setForm((f) => ({ ...f, ...change }));
  // Another protocol starts from its own address and name, unless they were typed.
  const choose = (kind: string) => {
    const next = kinds.find((k) => k.kind === kind);
    if (!next) return;
    const before = kinds.find((k) => k.kind === form.kind);
    const typed = (key: "name" | "base_url" | "model") =>
      form[key] !== "" && form[key] !== before?.[key] ? form[key] : next[key];
    setForm({ kind: next.kind, name: typed("name"), base_url: typed("base_url"), model: typed("model") });
  };
  return (
    <Form
      title={provider ? p("edit.title", { name: provider.name }) : p("new")}
      submit={provider ? p("save") : p("create")}
      write={() => (provider ? request("PUT", path(provider), form) : request("POST", ROOT, form))}
      {...closing}
    >
      <Labelled label={p("kind")} help={p("kind.help")}>
        {(control) => (
          <NativeSelect {...control} value={form.kind} onChange={(event) => choose(event.target.value)}>
            {kinds.map((k) => (
              <option key={k.kind} value={k.kind}>
                {k.name}
              </option>
            ))}
          </NativeSelect>
        )}
      </Labelled>
      <TextField
        label={p("name")}
        required
        maxLength={100}
        value={form.name}
        onValue={(name) => set({ name })}
      />
      <TextField
        label={p("address")}
        help={p("address.help")}
        type="url"
        required
        value={form.base_url}
        onValue={(base_url) => set({ base_url })}
      />
      <TextField
        label={p("model")}
        help={p("model.help")}
        maxLength={200}
        spellCheck={false}
        value={form.model}
        onValue={(model) => set({ model })}
      />
    </Form>
  );
}

function KeyForm({ provider, ...closing }: { provider: Provider } & Closing) {
  const [key, setKey] = useState("");
  return (
    <Form
      title={p("key.title", { name: provider.name })}
      submit={p("key.save")}
      write={() => request("PUT", path(provider, "/key"), { key })}
      {...closing}
    >
      <TextField
        label={p("key")}
        help={p("key.help")}
        type="password"
        autoComplete="off"
        required
        value={key}
        onValue={setKey}
      />
    </Form>
  );
}

function ConsentForm({ provider, classes, ...closing }: { provider: Provider; classes: string[] } & Closing) {
  const [chosen, setChosen] = useState(provider.consent?.classes ?? []);
  const choose = (name: string, on: boolean) =>
    setChosen((all) => (on ? [...all, name] : all.filter((other) => other !== name)));
  return (
    <Form
      title={p("consent.title", { name: provider.name })}
      submit={p("consent.give")}
      write={() =>
        request("PUT", path(provider, "/consent"), { base_url: provider.base_url, classes: chosen })
      }
      {...closing}
    >
      <fieldset className="flex min-w-0 flex-col gap-3 rounded-md border p-4">
        <legend className="px-1 wrap-anywhere">{p("consent.text", { address: provider.base_url })}</legend>
        {classes.map((name) => (
          <Label key={name}>
            <Checkbox checked={chosen.includes(name)} onCheckedChange={(on) => choose(name, on)} />
            {className(name)}
          </Label>
        ))}
      </fieldset>
      <p className="text-sm text-muted-foreground">{p("consent.never")}</p>
    </Form>
  );
}

function keyState({ key, key_hint }: Provider) {
  return key === "stored" && key_hint ? p("key.hint", { hint: key_hint }) : p(`key.${key}`);
}

function consentState({ consent }: Provider) {
  if (!consent) return p("consent.none");
  return p("consent.given", {
    classes: consent.classes.map(className).join(", "),
    who: consent.given_by || p("consent.someone"),
    when: dateTime(consent.given_at),
  });
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="wrap-anywhere">{children}</dd>
    </div>
  );
}

function ProviderCard({ provider, list, reload }: { provider: Provider; list: Listing; reload: () => void }) {
  const [open, setOpen] = useState<"edit" | "key" | "consent" | null>(null);
  const [told, setTold] = useState("");
  const action = useAction();
  const { name } = provider;
  const button = (word: ProviderWord, onClick: () => void) => (
    <RowButton text={p(word)} label={p(`${word}.label` as ProviderWord, { name })} onClick={onClick} />
  );
  const write = async (method: string, part: string, question?: ProviderWord) => {
    if (question && !(await confirmAction(p(question, { name })))) return;
    action.run(() => request(method, path(provider, part)).then(reload));
  };
  const test = () => {
    setTold("");
    action.run(async () => {
      const { models } = await request<{ models: string[] }>("POST", path(provider, "/test"));
      setTold(models.length ? p("tested", { name, models: models.join(", ") }) : p("tested.none", { name }));
    });
  };
  const closing = { onDone: reload, onCancel: () => setOpen(null) };
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex flex-wrap items-center gap-2">
          <h2 className="wrap-anywhere">{name}</h2>
          <Badge variant={provider.consent ? "default" : "secondary"}>
            {provider.consent ? p("state.on") : p("state.off")}
          </Badge>
        </CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <dl className="flex flex-col gap-3">
          <Fact label={p("address")}>{provider.base_url}</Fact>
          {provider.model && <Fact label={p("model")}>{provider.model}</Fact>}
          <Fact label={p("key")}>{keyState(provider)}</Fact>
          <Fact label={p("consent")}>{consentState(provider)}</Fact>
        </dl>
        <div className="flex flex-wrap gap-2">
          {button(provider.consent ? "consent.change" : "consent.review", () => setOpen("consent"))}
          {provider.consent && button("consent.revoke", () => write("DELETE", "/consent"))}
          {provider.consent && button("test", test)}
          {list.can_store_keys && button("key.set", () => setOpen("key"))}
          {provider.key === "stored" &&
            button("key.remove", () => write("DELETE", "/key", "key.remove.confirm"))}
          {button("edit", () => setOpen("edit"))}
          {button("delete", () => write("DELETE", "", "delete.confirm"))}
        </div>
        <p role="status" className="wrap-anywhere">
          {told}
        </p>
        {action.feedback}
        {open === "edit" && <ProviderForm provider={provider} kinds={list.kinds} {...closing} />}
        {open === "key" && <KeyForm provider={provider} {...closing} />}
        {open === "consent" && <ConsentForm provider={provider} classes={list.classes} {...closing} />}
      </CardContent>
    </Card>
  );
}

export default function ProvidersScreen() {
  const load = useLoad("ai providers", () => request<Listing>("GET", ROOT));
  const [adding, setAdding] = useState(false);
  const list = load.data;
  const added = () => {
    setAdding(false);
    load.reload();
  };
  return (
    <>
      <p className="max-w-xl text-muted-foreground">{p("intro")}</p>
      {!list ? (
        <Pending load={load} />
      ) : (
        <div className="flex w-full max-w-xl flex-col items-start gap-4 [&>[data-slot=card]]:w-full">
          {!list.can_store_keys && <p role="status">{p("noKeys")}</p>}
          {list.providers.length === 0 && <EmptyState>{p("empty")}</EmptyState>}
          {list.providers.map((provider) => (
            <ProviderCard key={provider.id} provider={provider} list={list} reload={load.reload} />
          ))}
          {adding ? (
            <ProviderForm kinds={list.kinds} onDone={added} onCancel={() => setAdding(false)} />
          ) : (
            <Button type="button" onClick={() => setAdding(true)}>
              {p("new")}
            </Button>
          )}
          {list.providers.length > 0 && (
            <Suspense fallback={<Loading />}>
              <UsePanel providers={list.providers} />
            </Suspense>
          )}
        </div>
      )}
    </>
  );
}
