import { useEffect, useState } from "react";

// Hash routes: the server has one page to serve, /admin/, whatever the screen.

export type Route =
  | { screen: "home" }
  | { screen: "collections" }
  | { screen: "newCollection" }
  | { screen: "media"; id?: string }
  | { screen: "seo" }
  | { screen: "site"; kind: "menu" | "global"; handle?: string }
  | { screen: "entries"; collection: string }
  | { screen: "fields"; collection: string }
  | { screen: "fieldSets" }
  | { screen: "entry"; collection: string; id: string }
  | { screen: "access"; page: string; id?: string };

const SCREENS: Record<string, Route> = {
  "": { screen: "home" },
  home: { screen: "home" },
  "new-collection": { screen: "newCollection" },
  "field-sets": { screen: "fieldSets" },
  seo: { screen: "seo" },
};

export function routeOf(hash: string): Route {
  const [first = "", collection, id] = hash.replace(/^#\/?/, "").split("/").map(decodeURIComponent);
  const plain = SCREENS[first];
  if (plain) return plain;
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
  seo: "#/seo",
  menus: "#/menus",
  globals: "#/globals",
  single: (kind: "menu" | "global", handle: string) => `#/${kind}s/${encodeURIComponent(handle)}`,
  entries: (collection: string) => `#/collections/${encodeURIComponent(collection)}`,
  fieldSets: () => "#/field-sets",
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
  const [hash, setHash] = useState(() => window.location.hash);
  useEffect(() => {
    let current = window.location.hash;
    const onChange = async () => {
      const next = window.location.hash;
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
