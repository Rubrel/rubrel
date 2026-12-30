import type { ComponentType } from "react";
import type { BlockSchema } from "../editor/schema";
import type { BlockProps } from "./block-context";

// The theme kit (rendering plan, section 3), server side: what a theme gives Rubrel's renderer, and
// what the renderer gives the theme. The view mirrors core/render.View in Go (ADR 0038).

export type View = {
  theme: { name: string; version: string };
  template: string;
  locale: string;
  mode: "public" | "preview";
  nonce: string;
  site: { defaultLocale: string };
  entry?: {
    id: string;
    collection: string;
    slug: string;
    locale: string;
    status: string;
    schemaVersion: number;
    url: string;
    fields: Record<string, unknown>;
    createdAt: string;
    updatedAt: string;
  };
  // What a home or index page lists.
  list?: {
    title: string;
    description?: string;
    url: string;
    items: ListItem[];
    previousUrl?: string;
    nextUrl?: string;
  };
  // The entries related to the entry, when its collection shows them.
  related?: ListItem[];
  // What the search page shows (core/render.SearchView).
  search?: {
    action: string;
    query: string;
    searched: boolean;
    total: number;
    fuzzy?: boolean;
    hits: {
      title: string;
      url: string;
      collection: string;
      snippet?: { text: string; match?: boolean }[];
    }[];
    facets?: { name: string; count: number; url: string; current?: boolean }[];
    previousUrl?: string;
    nextUrl?: string;
  };
  // The languages the page can be read in, its own included, when there are several (ADR 0103).
  languages?: LanguageLink[];
  // What the template declares in theme.json: published menus and global content, by handle.
  menus?: Record<string, MenuItem[]>;
  globals?: Record<string, Record<string, unknown>>;
};

export type ListItem = { title: string; url: string; description?: string; updatedAt: string };

// A link of a menu. Without a url it is a heading over its children.
export type MenuItem = { label: string; url?: string; current?: boolean; children?: MenuItem[] };

// A page in one language, under the name the language gives itself.
export type LanguageLink = { locale: string; name: string; url: string; current?: boolean };

export type Head = { title: string; meta?: { name: string; content: string }[] };

// A template renders a whole page body; head gives its title and meta, which Go escapes.
export type Template = { Body: ComponentType<{ view: View }>; head?: (view: View) => Head };

export type ThemeServer = {
  name: string;
  version: string;
  // The theme's block schemas; the core blocks are added by the kit.
  blocks: unknown[];
  components: Record<string, ComponentType<BlockProps>>;
  templates: Record<string, Template>;
};

export type { BlockProps, BlockSchema };
