import { Button } from "@/components/ui/button";
import { useRef, useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { getLocales, type Locales } from "../languages/locales";
import { w } from "../languages/language-words";
import { SchemaControl } from "../SchemaControl";
import { t } from "../seo-messages";
import { Pending, Problems, TextField } from "../ui";
import { fieldFor, getSettings, saveSettings } from "./settings";

// Spec: F-SEO-02, F-I18N-01, ADR-0051, ADR-0091: the site's name and description, and the languages it is
// written in. One save for both.

const fields = [fieldFor("title"), fieldFor("description")];

const tags = (value: string) => value.split(/[\s,]+/).filter(Boolean);

async function load() {
  const [settings, locales] = await Promise.all([getSettings(), getLocales()]);
  return { settings, locales };
}

function Form({ settings, locales }: { settings: Record<string, unknown>; locales: Locales }) {
  const typed = useRef({ title: settings.title, description: settings.description });
  const [main, setMain] = useState(locales.default);
  const [others, setOthers] = useState(locales.others.join(", "));
  const [error, setError] = useState<unknown>(null);
  const [saved, setSaved] = useState(false);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    setSaved(false);
    try {
      await saveSettings(typed.current);
      await request<Locales>("PUT", "/locales", { default: main.trim(), others: tags(others) });
      setSaved(true);
    } catch (failure) {
      setError(failure);
    }
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      onSubmit={submit}
      aria-label={t("general.title")}
    >
      <h2>{t("general.site")}</h2>
      {fields.map((field) => (
        <SchemaControl
          key={field.key}
          field={field}
          initial={settings[field.key]}
          disabled={false}
          onValue={(value) => {
            typed.current = { ...typed.current, [field.key]: value };
            setSaved(false);
          }}
        />
      ))}
      <h2>{w("languages.title")}</h2>
      <TextField
        label={w("languages.default")}
        help={w("languages.default.help")}
        required
        value={main}
        onValue={setMain}
      />
      <TextField
        label={w("languages.others")}
        help={w("languages.others.help")}
        value={others}
        onValue={setOthers}
      />
      <Button type="submit">{t("general.save")}</Button>
      <p role="status">{saved ? t("general.saved") : ""}</p>
      <Problems error={error} />
    </form>
  );
}

export default function GeneralScreen() {
  const loaded = useLoad("site-general", load);
  return (
    <>
      <p className="text-muted-foreground">{t("general.intro")}</p>
      {loaded.data ? <Form {...loaded.data} /> : <Pending load={loaded} />}
    </>
  );
}
