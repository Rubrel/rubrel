import { Button } from "@/components/ui/button";
import { useRef, useState, type FormEvent } from "react";
import { useLoad } from "../load";
import { SchemaControl } from "../SchemaControl";
import { t } from "../seo-messages";
import { Pending, Problems } from "../ui";
import { fieldFor, getSettings, properties, saveSettings, type Settings } from "./settings";
import { fieldOf } from "../scalar";
import "./ai.css";

// Spec: F-SEO-02, ADR-0051: what the site tells AI agents: llms.txt, and the preferences declared in
// robots.txt. They state a wish; the policy that decides is on the agent traffic screen.

const publish = [fieldFor("llms_txt"), fieldFor("details")];

const signals = Object.entries(properties.content_signals.properties).map(([key, property]) => ({
  ...fieldOf(key, property),
  labels: { "": t("signal.none"), yes: t("signal.yes"), no: t("signal.no") },
}));

function Form({ initial }: { initial: Settings }) {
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
    const { llms_txt, details, content_signals } = current.current;
    saveSettings({ llms_txt, details, content_signals }).then(() => setSaved(true), setError);
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      onSubmit={submit}
      aria-label={t("ai.title")}
    >
      {publish.map((field) => (
        <SchemaControl
          key={field.key}
          field={field}
          initial={initial[field.key]}
          disabled={false}
          onValue={(value) => change({ [field.key]: value })}
        />
      ))}
      <fieldset className="admin-signals">
        <legend>{properties.content_signals.title}</legend>
        <p className="text-xs text-muted-foreground">{properties.content_signals.description}</p>
        {signals.map((field) => (
          <SchemaControl
            key={field.key}
            field={field}
            initial={initial.content_signals[field.key]}
            disabled={false}
            onValue={(value) =>
              change({
                content_signals: { ...current.current.content_signals, [field.key]: String(value ?? "") },
              })
            }
          />
        ))}
      </fieldset>
      <Button type="submit">{t("ai.save")}</Button>
      <p role="status">{saved ? t("ai.saved") : ""}</p>
      <Problems error={error} />
    </form>
  );
}

export default function AiScreen() {
  const loaded = useLoad("site-ai", getSettings);
  return (
    <>
      <p className="text-muted-foreground">{t("ai.intro")}</p>
      {loaded.data ? <Form initial={loaded.data} /> : <Pending load={loaded} />}
    </>
  );
}
