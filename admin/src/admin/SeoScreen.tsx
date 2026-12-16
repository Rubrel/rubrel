import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Table, TableHeader, TableRow, TableHead, TableBody, TableCell } from "@/components/ui/table";
import { lazy, Suspense, useRef, useState, type FormEvent } from "react";
import schema from "../../../core/seo/settings.schema.json";
import { request } from "./api";
import { useLoad } from "./load";
import { fieldOf } from "./scalar";
import { SchemaControl } from "./SchemaControl";
import { t } from "./seo-messages";
import { Pending, Problems, TextField, EmptyState, TableCard } from "./ui";
import "./seo.css";

// Agent traffic is read less often than the settings: its code comes when the screen has opened.
const AgentTraffic = lazy(() => import("./agents/AgentTraffic"));
const LanguagesForm = lazy(() => import("./languages/LanguagesForm"));

// Spec: F-SEO-01, F-SEO-02, ADR-0051: what the site tells search engines and agents, and its
// redirects.

type Settings = Record<string, unknown> & { content_signals: Record<string, string> };

type Redirect = { id: string; from: string; to: string; status: number; automatic: boolean };

const general = (["title", "description", "details", "llms_txt"] as const).map((key) =>
  fieldOf(key, schema.properties[key]),
);

const signals = Object.entries(schema.properties.content_signals.properties).map(([key, property]) => ({
  ...fieldOf(key, property),
  labels: { "": t("signal.none"), yes: t("signal.yes"), no: t("signal.no") },
}));

function SettingsForm({ initial }: { initial: Settings }) {
  const current = useRef(initial);
  const [error, setError] = useState<unknown>(null);
  const [saved, setSaved] = useState(false);
  const change = (patch: Partial<Settings>) => {
    current.current = { ...current.current, ...patch };
    setSaved(false);
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    request<Settings>("PUT", "/seo/settings", current.current).then(() => setSaved(true), setError);
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      onSubmit={submit}
      aria-label={t("seo.title")}
    >
      {general.map((field) => (
        <SchemaControl
          key={field.key}
          field={field}
          initial={initial[field.key]}
          disabled={false}
          onValue={(value) => change({ [field.key]: value })}
        />
      ))}
      <fieldset className="admin-signals">
        <legend>{schema.properties.content_signals.title}</legend>
        <p className="text-xs text-muted-foreground">{schema.properties.content_signals.description}</p>
        {signals.map((field) => (
          <SchemaControl
            key={field.key}
            field={field}
            initial={initial.content_signals[field.key]}
            disabled={false}
            onValue={(value) =>
              change({
                content_signals: {
                  ...current.current.content_signals,
                  [field.key]: String(value ?? ""),
                },
              })
            }
          />
        ))}
      </fieldset>
      <Button type="submit">{t("seo.save")}</Button>
      <p role="status">{saved ? t("seo.saved") : ""}</p>
      <Problems error={error} />
    </form>
  );
}

function NewRedirect({ onAdded }: { onAdded: (redirect: Redirect) => void }) {
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [status, setStatus] = useState(301);
  const [error, setError] = useState<unknown>(null);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    request<Redirect>("POST", "/redirects", { from, to, status }).then((added) => {
      setFrom("");
      setTo("");
      onAdded(added);
    }, setError);
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      onSubmit={submit}
      aria-label={t("redirects.add")}
    >
      <TextField
        label={t("redirects.from")}
        help={t("redirects.from.help")}
        required
        value={from}
        onValue={setFrom}
      />
      <TextField
        label={t("redirects.to")}
        help={t("redirects.to.help")}
        required
        value={to}
        onValue={setTo}
      />
      <Label className="flex flex-col gap-1.5">
        {t("redirects.status")}
        <NativeSelect className="w-full" value={status} onChange={(e) => setStatus(Number(e.target.value))}>
          <NativeSelectOption value={301}>{t("redirects.301")}</NativeSelectOption>
          <NativeSelectOption value={302}>{t("redirects.302")}</NativeSelectOption>
        </NativeSelect>
      </Label>
      <Button variant="outline" type="submit">
        {t("redirects.add")}
      </Button>
      <Problems error={error} />
    </form>
  );
}

function RedirectTable({ all, onDelete }: { all: Redirect[]; onDelete: (redirect: Redirect) => void }) {
  if (all.length === 0) return <EmptyState>{t("redirects.empty")}</EmptyState>;
  return (
    <TableCard role="region" aria-label={t("redirects.title")} tabIndex={0}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{t("redirects.from")}</TableHead>
            <TableHead scope="col">{t("redirects.to")}</TableHead>
            <TableHead scope="col">{t("redirects.status")}</TableHead>
            <TableHead scope="col">{t("redirects.origin")}</TableHead>
            <TableHead scope="col">{t("redirects.action")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {all.map((redirect) => (
            <TableRow key={redirect.id}>
              <TableHead scope="row">{redirect.from}</TableHead>
              <TableCell>{redirect.to}</TableCell>
              <TableCell>{redirect.status}</TableCell>
              <TableCell>{redirect.automatic ? t("redirects.automatic") : t("redirects.manual")}</TableCell>
              <TableCell>
                <Button
                  variant="ghost"
                  type="button"

                  aria-label={t("redirects.deleteFrom", { from: redirect.from })}
                  onClick={() => onDelete(redirect)}
                >
                  {t("redirects.delete")}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableCard>
  );
}

function Redirects({ initial }: { initial: Redirect[] }) {
  const [all, setAll] = useState(initial);
  const [error, setError] = useState<unknown>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const remove = (gone: Redirect) => {
    setError(null);
    request("DELETE", `/redirects/${encodeURIComponent(gone.id)}`).then(() => {
      setAll((now) => now.filter((redirect) => redirect.id !== gone.id));
      // The button that had the focus is gone with its row.
      heading.current?.focus();
    }, setError);
  };
  return (
    <section className="admin-redirects">
      <h2 ref={heading} tabIndex={-1}>
        {t("redirects.title")}
      </h2>
      <p className="text-xs text-muted-foreground">{t("redirects.help")}</p>
      <RedirectTable all={all} onDelete={remove} />
      <Problems error={error} />
      <NewRedirect onAdded={(added) => setAll((now) => [added, ...now])} />
    </section>
  );
}

async function load() {
  const [settings, { redirects }] = await Promise.all([
    request<Settings>("GET", "/seo/settings"),
    request<{ redirects: Redirect[] }>("GET", "/redirects"),
  ]);
  return { settings, redirects };
}

export default function SeoScreen() {
  const loaded = useLoad("seo", load);
  return (
    <>
      {!loaded.data ? (
        <Pending load={loaded} />
      ) : (
        <>
          <SettingsForm initial={loaded.data.settings} />
          <Suspense fallback={null}>
            <LanguagesForm />
          </Suspense>
          <Redirects initial={loaded.data.redirects} />
          <Suspense fallback={null}>
            <AgentTraffic />
          </Suspense>
        </>
      )}
    </>
  );
}
