import hero from "../../../themes/demo/blocks/hero.schema.json";
import { serve, type ThemeServer } from "../theme/server";
import { Hero } from "./Hero";
import { Entry, Home, Index, NotFound, Search, Term } from "./templates";

// The demo theme's server entry (ADR 0039): its components and templates, bundled with the kit's
// renderer into themes/demo/server/renderer.cjs by `npm run build:server`.

export const demoServer: ThemeServer = {
  name: "demo",
  version: "0.1.0",
  blocks: [hero],
  components: { hero: Hero },
  templates: {
    entry: { Body: Entry },
    term: { Body: Term },
    index: { Body: Index, head: (view) => ({ title: view.list?.title ?? "" }) },
    home: { Body: Home, head: () => ({ title: "Rubrel" }) },
    "404": { Body: NotFound, head: () => ({ title: "Page not found" }) },
    search: {
      Body: Search,
      head: (view) => ({ title: view.search?.query ? `Search: ${view.search.query}` : "Search" }),
    },
  },
};

// Started as a program, not when imported by a test.
if (process.argv[1]?.endsWith("renderer.cjs")) serve(demoServer);
