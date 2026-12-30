# @rubrel/client

TypeScript client of the Rubrel REST API. No dependency: it needs `fetch` (Node 20 or later, any current browser).

```ts
import { createClient, RubrelError } from "@rubrel/client";

const rubrel = createClient({ baseUrl: "https://www.example.com", token: process.env.RUBREL_TOKEN });

const { entries } = await rubrel.listEntries({
  collection: "articles",
  filter: JSON.stringify({ topic: { eq: "4f0c…" } }),
  "page[size]": 10,
});

try {
  await rubrel.createEntry({ collection: "articles", body: { slug: "hello", data: { title: "Hello" } } });
} catch (error) {
  if (error instanceof RubrelError && error.problem?.code === "conflict") {
    // The slug is taken.
  } else throw error;
}
```

There is one method per operation of `api/openapi.json`. Its input holds the path and query parameters by name, and
the request body as `body`. A token that reads drafts or writes belongs on a server, never in a page.

The types of what a page shows are at `@rubrel/client/view`, and as a JSON Schema at
`@rubrel/client/view.schema.json`: a front end that gives its data this shape can use the block components of a theme.

```ts
import type { View } from "@rubrel/client/view";
```

They describe the version of Rubrel they come from: a later one may add properties, so do not refuse unknown ones. No
route serves a view: Rubrel gives it to the theme's engine only
([ADR 0104](../../docs/adr/0104-view-types-mcp-apps-and-webmcp.md)).

`src/generated.ts`, `src/view.ts` and `schema/view.schema.json` are generated: change the API or the view in Go, then run `make generate`. `make sdk` builds `dist/`, `make front-sdk`
checks and tests the client. The package is not published yet
([ADR 0095](../../docs/adr/0095-typescript-client-generated-from-openapi.md)).
