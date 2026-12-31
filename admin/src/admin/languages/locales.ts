import { useEffect, useState } from "react";
import { locale } from "../../i18n";
import { request } from "../api";

// Spec: F-I18N-01, ADR 0091: the languages of the site, read by the screens that show them.

export type Locales = { default: string; others: string[] };

export const allOf = (l: Locales) => [l.default, ...l.others];

export const isMultilingual = (l: Locales | undefined) => !!l?.others?.length;

export const getLocales = () => request<Locales>("GET", "/locales");

// The name of a language in the language of the admin, with its tag: what tells two variants apart.
export function languageName(tag: string): string {
  let name: string | undefined;
  try {
    name = new Intl.DisplayNames([locale], { type: "language" }).of(tag);
  } catch {
    // A tag the browser does not know is shown as it is.
  }
  return name && name !== tag ? `${name} (${tag})` : tag;
}

// Absent until it is known, and when it cannot be read: nothing about languages is shown then.
export function useLocales(): Locales | undefined {
  const [locales, setLocales] = useState<Locales>();
  useEffect(() => {
    let gone = false;
    getLocales().then(
      (found) => !gone && setLocales(found),
      () => undefined,
    );
    return () => {
      gone = true;
    };
  }, []);
  return locales;
}

// The entry of a menu or of global content to show: the one asked for, else the one in the default
// language. A site with one language has one entry, and nothing more is asked of it.
export async function versionOf<E extends { id: string; locale?: string }>(
  entries: E[],
  id?: string,
): Promise<E | undefined> {
  if (entries.length < 2) return entries[0];
  const wanted = id ? undefined : (await getLocales()).default;
  return entries.find((e) => (id ? e.id === id : e.locale === wanted)) ?? entries[0];
}

// Two versions of a page often have one title: what to add to their names to tell them apart, which
// is nothing when all of them are in one language.
export function languageTag(entries: { locale?: string }[]) {
  const mixed = new Set(entries.map((e) => e.locale)).size > 1;
  return (entry: { locale?: string }) => (mixed ? `, ${entry.locale}` : "");
}
