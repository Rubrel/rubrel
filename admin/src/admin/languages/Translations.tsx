import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useState } from "react";
import { entryPath, request, type Entry } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { m } from "../messages";
import { href } from "../router";
import { Problems } from "../ui";
import { allOf, isMultilingual, languageName, useLocales, type Locales } from "./locales";
import { w } from "./language-words";

// Spec: F-I18N-01, ADR 0091: the versions of an entry, one a language, and how to make the missing ones.
// A site with one language shows nothing.

export type TranslationsProps = {
  collection: string;
  id: string;
  canCreate: boolean;
  // Saves what is not saved; false keeps the reader where they are. Without it, `unsaved` asks.
  leave?: () => Promise<boolean>;
  unsaved?: boolean;
  // Shows another version; the entry editor at its address unless said otherwise.
  open?: (id: string) => void;
};

type Translation = { id: string; locale: string; online: boolean; outdated?: boolean };

const mark = (key: "languages.offline" | "languages.outdated") => <Badge variant="outline">{w(key)}</Badge>;

function Versions({ locales, ...props }: TranslationsProps & { locales: Locales }) {
  const path = `${entryPath(props.collection, props.id)}/translations`;
  const load = useLoad(path, () => request<{ translations: Translation[] }>("GET", path));
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  if (!load.data) return <Problems error={load.error} />;
  const found = load.data.translations;
  const go = async (make: () => Promise<string>) => {
    setError(undefined);
    setBusy(true);
    try {
      const may = props.leave
        ? await props.leave()
        : !props.unsaved || (await confirmAction(m("save.leave")));
      if (may) {
        const id = await make();
        if (props.open) props.open(id);
        else location.assign(href.entry(props.collection, id));
      }
    } catch (failure) {
      setError(failure);
    }
    setBusy(false);
  };
  return (
    <nav aria-label={w("languages.title")} className="flex w-full flex-col items-start gap-2">
      <ul className="flex flex-wrap items-center gap-2">
        {allOf(locales).map((locale) => {
          const version = found.find((t) => t.locale === locale);
          const language = languageName(locale);
          let item = null;
          if (version?.id === props.id) {
            item = (
              <Badge variant="secondary" aria-current="true">
                {w("languages.current", { language })}
              </Badge>
            );
          } else if (version) {
            item = (
              <Button variant="outline" size="sm" disabled={busy} onClick={() => go(async () => version.id)}>
                {w("languages.open", { language })}
                {!version.online && mark("languages.offline")}
              </Button>
            );
          } else if (props.canCreate) {
            const create = () => request<Entry>("POST", path, { locale }).then((made) => made.id);
            item = (
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => go(create)}>
                {w("languages.add", { language })}
              </Button>
            );
          }
          return (
            item && (
              <li key={locale} className="flex flex-wrap items-center gap-2">
                {item}
                {version?.outdated && mark("languages.outdated")}
              </li>
            )
          );
        })}
      </ul>
      <Problems error={error} />
    </nav>
  );
}

type Props = Omit<TranslationsProps, "id"> & { id?: string; fields?: { shared?: boolean }[] };

export default function Translations({ id, fields, ...props }: Props) {
  const locales = useLocales();
  // A menu that was never saved has no version yet.
  if (!id || !locales || !isMultilingual(locales)) return null;
  return (
    <>
      <Versions key={id} id={id} locales={locales} {...props} />
      {fields?.some((f) => f.shared) && (
        <p className="text-xs text-muted-foreground">{w("languages.shared")}</p>
      )}
    </>
  );
}
