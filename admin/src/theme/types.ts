import type { ComponentType, ReactNode } from "react";
import type { BlockSchema } from "../editor/schema";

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
};

// A block's component receives its props, defaults filled in, and its children for a container. Go
// resolves the block's style classes and HTML id (ADR 0042): the component prints them on its root
// element, next to its own classes, and computes nothing.
export type BlockProps = {
  attrs: Record<string, unknown>;
  children?: ReactNode;
  className?: string;
  id?: string;
};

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

export type { BlockSchema };
