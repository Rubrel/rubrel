import type { Page, Route } from "@playwright/test";

// The server of the admin tests: the API routes the screens call, kept in memory, so the end-to-end
// gate runs with no server. The Go tests cover the real ones.

type Data = Record<string, unknown>;

export type FakeEntry = { id: string; slug: string; status: string; data: Data; updated_at: string };

type FakeCollection = { handle: string; name: string; url_pattern?: string; sort: string; schema: unknown };

export const SESSION = {
  user: { id: "u1", email: "ada@example.com", name: "Ada" },
  csrf_token: "csrf-value",
  permissions: { manage_schema: true, manage_styles: true },
};

export const ARTICLES: FakeCollection = {
  handle: "articles",
  name: "Articles",
  url_pattern: "/articles/{slug}",
  sort: "date",
  schema: {
    type: "object",
    required: ["title"],
    properties: {
      title: { type: "string", title: "Title", minLength: 1 },
      summary: { type: "string", title: "Summary" },
      body: { type: "object", properties: { type: { const: "doc" } } },
    },
  },
};

export const doc = (text: string) => ({
  type: "doc",
  content: [{ type: "paragraph", content: [{ type: "text", text }] }],
});

export const entryOf = (title: string, body: unknown = doc("First words")): FakeEntry => ({
  id: "e1",
  slug: "first",
  status: "draft",
  updated_at: "2026-12-14T09:00:00Z",
  data: { title, body },
});

export type FakeApi = {
  signedIn: boolean;
  collections: FakeCollection[];
  entries: FakeEntry[];
  // Every write received, as "METHOD path".
  writes: string[];
  // The status the next saves answer instead of saving.
  failSaves: number;
};

const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, json: body });

const refuse = (route: Route, status: number, detail: string) => json(route, { detail }, status);

function session(api: FakeApi, route: Route) {
  const request = route.request();
  if (request.method() === "POST") {
    if (request.postDataJSON().token !== "good-token") return refuse(route, 401, "refused");
    api.signedIn = true;
    return json(route, SESSION);
  }
  if (!api.signedIn) return refuse(route, 401, "no session");
  if (request.method() === "DELETE") {
    api.signedIn = false;
    return route.fulfill({ status: 204 });
  }
  return json(route, SESSION);
}

function collections(api: FakeApi, route: Route, handle: string | undefined) {
  if (route.request().method() === "POST") {
    const created = route.request().postDataJSON() as FakeCollection;
    api.collections.push(created);
    return json(route, created, 201);
  }
  if (!handle) return json(route, { collections: api.collections });
  const found = api.collections.find((c) => c.handle === handle);
  return found ? json(route, found) : refuse(route, 404, "Not found");
}

function entries(api: FakeApi, route: Route, id: string | undefined, preview: boolean) {
  const request = route.request();
  const method = request.method();
  if (preview) return json(route, { url: "/preview/abc", expires_at: "2030-01-01T00:00:00Z" });
  if (!id && method === "GET") return json(route, { entries: api.entries, page: {} });
  if (!id) {
    const created = { ...entryOf(""), ...request.postDataJSON(), id: `e${api.entries.length + 1}` };
    api.entries.push(created);
    return json(route, created, 201);
  }
  const found = api.entries.find((e) => e.id === id);
  if (!found) return refuse(route, 404, "Not found");
  if (method === "PUT") {
    if (api.failSaves) return refuse(route, api.failSaves, "The server refused the draft.");
    Object.assign(found, request.postDataJSON());
  }
  return json(route, found);
}

function answer(api: FakeApi, route: Route) {
  const request = route.request();
  const method = request.method();
  const [root, handle, sub, id, action] = new URL(request.url()).pathname.split("/").slice(3);
  if (method !== "GET") api.writes.push(`${method} ${new URL(request.url()).pathname.slice(7)}`);
  if (root === "session") return session(api, route);
  if (!api.signedIn) return refuse(route, 401, "no session");
  if (method !== "GET" && request.headers()["x-csrf-token"] !== SESSION.csrf_token) {
    return refuse(route, 403, "no CSRF value");
  }
  if (sub === "entries") return entries(api, route, id, action === "preview");
  return collections(api, route, handle);
}

export async function fakeApi(page: Page, initial: Partial<FakeApi> = {}): Promise<FakeApi> {
  const api: FakeApi = {
    signedIn: true,
    collections: [ARTICLES],
    entries: [],
    writes: [],
    failSaves: 0,
    ...initial,
  };
  await page.route("**/api/v1/**", (route) => answer(api, route));
  await page.route("**/preview/abc", (route) =>
    route.fulfill({ contentType: "text/html", body: "<!doctype html><title>p</title><main>page</main>" }),
  );
  return api;
}
