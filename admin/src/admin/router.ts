import { useEffect, useState } from "react";

// Hash routes: the server has one page to serve, /admin/, whatever the screen.

export type Route =
  | { screen: "home" }
  | { screen: "collections" }
  | { screen: "newCollection" }
  | { screen: "media"; id?: string }
  | { screen: "settings"; page: SettingsPage }
  | { screen: "site"; kind: "menu" | "global"; handle?: string }
  | { screen: "entries"; collection: string }
  | { screen: "fields"; collection: string }
  | { screen: "fieldSets" }
  | { screen: "extensions" }
  | { screen: "entry"; collection: string; id: string }
  | { screen: "access"; page: string; id?: string };

// The site's settings, one screen each (what was once a single "Search and agents" screen).
export const SETTINGS_PAGES = ["general", "redirects", "ai", "providers", "traffic"] as const;
export type SettingsPage = (typeof SETTINGS_PAGES)[number];

// Addresses that were and still lead somewhere: the old screen is now the general settings.
const ALIASES: Record<string, string> = { "#/seo": "#/settings/general", "#/settings": "#/settings/general" };
export const canonical = (hash: string) => ALIASES[hash] ?? hash;

const SCREENS: Record<string, Route> = {
  "": { screen: "home" },
  home: { screen: "home" },
  "new-collection": { screen: "newCollection" },
  "field-sets": { screen: "fieldSets" },
  extensions: { screen: "extensions" },
};

export function routeOf(hash: string): Route {
  const [first = "", collection, id] = hash.replace(/^#\/?/, "").split("/").map(decodeURIComponent);
  const plain = SCREENS[first];
  if (plain) return plain;
  if (first === "seo" || first === "settings") {
    const page = SETTINGS_PAGES.find((name) => name === collection);
    return { screen: "settings", page: page ?? "general" };
  }
  if (first === "fields" && collection) return { screen: "fields", collection };
  if (first === "media") return { screen: "media", id: collection };
  if (/^(users|roles|audit|webhooks|import|help|profile)$/.test(first))
    return { screen: "access", page: first, id: collection };
  if (/^(menu|global)s$/.test(first)) {
    return { screen: "site", kind: first === "menus" ? "menu" : "global", handle: collection };
  }
  if (first !== "collections" || !collection) return { screen: "collections" };
  return id ? { screen: "entry", collection, id } : { screen: "entries", collection };
}

export const href = {
  home: "#/home",
  collections: "#/collections",
  newCollection: "#/new-collection",
  media: "#/media",
  asset: (id: string) => `#/media/${encodeURIComponent(id)}`,
  access: (page: string, id?: string) => `#/${page}${id ? `/${encodeURIComponent(id)}` : ""}`,
  settings: (page: SettingsPage) => `#/settings/${page}`,
  menus: "#/menus",
  globals: "#/globals",
  single: (kind: "menu" | "global", handle: string) => `#/${kind}s/${encodeURIComponent(handle)}`,
  entries: (collection: string) => `#/collections/${encodeURIComponent(collection)}`,
  fieldSets: () => "#/field-sets",
  extensions: "#/extensions",
  fields: (collection: string) => `#/fields/${encodeURIComponent(collection)}`,
  entry: (collection: string, id: string) =>
    `#/collections/${encodeURIComponent(collection)}/${encodeURIComponent(id)}`,
};

export const go = (to: string) => window.location.assign(to);

// A screen with unsaved work asks to be saved before it is left; false keeps it.
let guard: (() => Promise<boolean>) | undefined;

export function guardLeave(next: () => Promise<boolean>) {
  guard = next;
  return () => {
    if (guard === next) guard = undefined;
  };
}

export const mayLeave = () => guard?.() ?? Promise.resolve(true);

export function useRoute(): Route {
  const [hash, setHash] = useState(() => canonical(window.location.hash));
  useEffect(() => {
    // The old address is replaced by the new, so that the navigation marks the screen and Back is not trapped.
    if (canonical(window.location.hash) !== window.location.hash) {
      window.history.replaceState(null, "", canonical(window.location.hash));
    }
    let current = window.location.hash;
    const onChange = async () => {
      const next = canonical(window.location.hash);
      if (next !== window.location.hash) window.history.replaceState(null, "", next);
      if (next === current) return;
      if (await mayLeave()) {
        current = next;
        setHash(next);
      } else {
        // replaceState fires no hashchange.
        window.history.replaceState(null, "", current || href.collections);
      }
    };
    window.addEventListener("hashchange", onChange);
    return () => window.removeEventListener("hashchange", onChange);
  }, []);
  return routeOf(hash);
}
