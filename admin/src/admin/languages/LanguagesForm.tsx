import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { useLoad } from "../load";
import { Pending, Problems, TextField } from "../ui";
import { getLocales, type Locales } from "./locales";
import { w } from "./language-words";

// Spec: F-I18N-01, ADR 0091: which languages the site is written in. The server validates them.

const tags = (value: string) => value.split(/[\s,]+/).filter(Boolean);

function Form({ initial }: { initial: Locales }) {
  const [main, setMain] = useState(initial.default);
  const [others, setOthers] = useState(initial.others.join(", "));
  const [error, setError] = useState<unknown>(null);
  const [saved, setSaved] = useState(false);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    setSaved(false);
    request<Locales>("PUT", "/locales", { default: main.trim(), others: tags(others) }).then(
      () => setSaved(true),
      setError,
    );
  };
  return (
    <form
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      onSubmit={submit}
      aria-labelledby="languages-title"
    >
      <h2 id="languages-title">{w("languages.title")}</h2>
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
      <Button variant="outline" type="submit">
        {w("languages.save")}
      </Button>
      <p role="status">{saved ? w("languages.saved") : ""}</p>
      <Problems error={error} />
    </form>
  );
}

export default function LanguagesForm() {
  const load = useLoad("locales", getLocales);
  return load.data ? <Form initial={load.data} /> : <Pending load={load} />;
}
