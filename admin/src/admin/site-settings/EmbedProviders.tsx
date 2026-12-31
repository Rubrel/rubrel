import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { request } from "../api";
import { useLoad } from "../load";
import { fieldOf } from "../scalar";
import { SchemaControl } from "../SchemaControl";
import { t } from "../seo-messages";
import { Pending, Problems } from "../ui";

// Spec: F-EDIT-01, ADR-0102: the sites whose videos visitors may start on the pages. None is on by default:
// it is a decision about the privacy of the visitors.

type Provider = { name: string; title: string; enabled: boolean };
type Settings = { providers: Provider[] };

function Form({ providers }: Settings) {
  const [on, setOn] = useState(() => providers.filter((p) => p.enabled).map((p) => p.name));
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    request<Settings>("PUT", "/embeds/settings", { providers: on }).then(() => setSaved(true), setError);
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4"
      onSubmit={submit}
      aria-label={t("embeds.title")}
    >
      <h2>{t("embeds.title")}</h2>
      <p className="text-muted-foreground">{t("embeds.help")}</p>
      {providers.map(({ name, title, enabled }) => (
        <SchemaControl
          key={name}
          field={fieldOf(name, { type: "boolean", title })}
          initial={enabled}
          disabled={false}
          onValue={(value) => {
            setOn((names) => (value ? [...names, name] : names.filter((other) => other !== name)));
            setSaved(false);
          }}
        />
      ))}
      <Button type="submit">{t("embeds.save")}</Button>
      <p role="status">{saved ? t("embeds.saved") : ""}</p>
      <Problems error={error} />
    </form>
  );
}

export default function EmbedProviders() {
  const loaded = useLoad("embeds", () => request<Settings>("GET", "/embeds/settings"));
  return loaded.data ? <Form {...loaded.data} /> : <Pending load={loaded} />;
}
