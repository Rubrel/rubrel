import { useEffect, useState } from "react";
import { request } from "../api";
import type { Field } from "../model";
import type { Route } from "../router";

// Spec: F-AIDE-01, F-AIDE-02, ADR 0079: the help is served, one catalog for the signed-in person and
// the language of the page, fetched once and shared by the panel, the hints, the tooltips and the tour.

export type HelpStep = { target?: string; title: string; body: string };
export type HelpEntry = { hint?: string; tooltip?: string; panel?: string; steps?: HelpStep[] };
export type HelpCatalog = { locale: string; entries: Record<string, HelpEntry>; seen: string[] };

const language = () => document.documentElement.lang || "en";

let loaded: Promise<HelpCatalog> | undefined;

// A failure is not kept: the help is retried the next time something asks, and nothing waits for it.
export function loadHelp(): Promise<HelpCatalog> {
  loaded ??= request<HelpCatalog>("GET", `/admin/help?locale=${encodeURIComponent(language())}`)
    .then((c) => {
      // Whatever else answers is not help, and must not break a screen.
      if (!c?.entries || !Array.isArray(c.seen)) throw new Error("not a help catalog");
      return c;
    })
    .catch((error: unknown) => {
      loaded = undefined;
      throw error;
    });
  return loaded;
}

// Forgets the catalog: after a sign-in (another person) or an override (another text).
export const forgetHelp = () => {
  loaded = undefined;
};

if (typeof window !== "undefined") window.addEventListener("rubrel:signed-in", forgetHelp);

// The catalog, undefined until it is here and when the server could not give it: the screens work
// without help, so none of them waits for it.
export function useHelp(): HelpCatalog | undefined {
  const [catalog, setCatalog] = useState<HelpCatalog>();
  useEffect(() => {
    let current = true;
    loadHelp().then(
      (c) => current && setCatalog(c),
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, []);
  return catalog;
}

// The name of the screen a route is on: the key `screen.<name>`.
export function screenName(route: Route) {
  if (route.screen === "access") return route.page;
  if (route.screen === "settings") return `settings.${route.page}`;
  return route.screen === "site" ? `${route.kind}s` : route.screen;
}

// A tour is remembered for the person once finished or dismissed, and can be had again.
export async function setSeen(name: string, seen: boolean) {
  await request(seen ? "PUT" : "DELETE", `/admin/help/tours/${encodeURIComponent(name)}`);
  const catalog = await loadHelp().catch(() => undefined);
  if (catalog)
    catalog.seen = seen
      ? [...catalog.seen, `tour.${name}`]
      : catalog.seen.filter((t) => t !== `tour.${name}`);
}

// The fields of a collection with the served hint, and the tooltip, of each: what the site wrote, else
// what a module declared, else what the schema says (ADR 0079). The group's fields take the group's path.
export function helped(
  catalog: HelpCatalog | undefined,
  collection: string,
  fields: Field[],
  prefix = "",
): Field[] {
  if (!catalog) return fields;
  return fields.map((field) => {
    if (!field.key) return field;
    const path = prefix + field.key;
    const entry = catalog.entries[`field.${collection}.${path}`];
    const next: Field = { ...field, help: entry?.hint ?? field.help, tip: entry?.tooltip };
    if (field.fields) next.fields = helped(catalog, collection, field.fields, `${path}.`);
    return next;
  });
}

// The help of a collection's fields, for the entry's form.
export function useHelpedFields(collection: string, fields: Field[]): Field[] {
  return helped(useHelp(), collection, fields);
}
