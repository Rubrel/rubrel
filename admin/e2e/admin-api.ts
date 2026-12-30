import { readFileSync } from "node:fs";
import type { Page, Route } from "@playwright/test";
import { newShelves, shelves, type Shelves, media, photoOf, PIXEL, type FakeAsset } from "./media-api";

// The server of the admin tests: the API routes the screens call, kept in memory, so the end-to-end
// gate runs with no server. The Go tests cover the real ones.

type Data = Record<string, unknown>;

// The help the server ships, as it serves it (F-AIDE-01): the file the Go server embeds.
const SHIPPED_HELP = JSON.parse(
  readFileSync(new URL("../../core/help/catalog/en.json", import.meta.url), "utf8"),
) as Record<string, unknown>;

export type FakeEntry = {
  id: string;
  slug: string;
  status: string;
  data: Data;
  updated_at: string;
  revision?: number;
  published_revision?: number;
  has_unpublished_changes?: boolean;
};

type FakeCollection = {
  handle: string;
  name: string;
  url_pattern?: string;
  sort: string;
  related?: boolean;
  definition?: unknown;
  schema?: unknown;
  model?: unknown;
  can_publish?: boolean;
  can_create?: boolean;
  can_delete?: boolean;
  read_only_fields?: string[];
};

export const SESSION = {
  user: { id: "u1", email: "ada@example.com", name: "Ada" },
  csrf_token: "csrf-value",
  permissions: {
    manage_schema: true,
    manage_styles: true,
    manage_settings: true,
    read_users: true,
    read_audit: true,
    manage_webhooks: true,
    manage_imports: true,
    read_media: true,
    delete_media: true,
  },
};

export const ARTICLES: FakeCollection = {
  handle: "articles",
  name: "Articles",
  url_pattern: "/articles/{slug}",
  can_publish: true,
  can_create: true,
  can_delete: true,
  sort: "date",
  model: {
    blueprints: [
      {
        key: "default",
        fields: [
          { key: "title", type: "text", label: "Title", required: true },
          { key: "summary", type: "text", label: "Summary" },
          { key: "body", type: "blocks" },
        ],
      },
    ],
  },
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
  revision: 1,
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
  // The theme the session names.
  theme?: string;
  // The data of each revision, by number, kept as it was saved.
  revisions: Map<number, Data>;
  assets: FakeAsset[];
  shelves: Shelves;
  // The help the server serves, by key; the shipped one when a test gives none (F-AIDE-01).
  help: Record<string, unknown>;
  // The tours this person has seen. The first one is seen by default, so that it does not start in
  // the tests of something else.
  toursSeen: string[];
  settings: Data;
  redirects: FakeRedirect[];
  // The providers of embedded videos turned on.
  embeds: string[];
};

type FakeRedirect = { id: string; from: string; to: string; status: number; automatic: boolean };

const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, json: body });

const refuse = (route: Route, status: number, detail: string) => json(route, { detail }, status);

function session(api: FakeApi, route: Route) {
  const request = route.request();
  if (request.method() === "POST") {
    if (request.postDataJSON().token !== "good-token") return refuse(route, 401, "refused");
    api.signedIn = true;
    return json(route, { ...SESSION, theme: api.theme });
  }
  if (!api.signedIn) return refuse(route, 401, "no session");
  if (request.method() === "DELETE") {
    api.signedIn = false;
    return route.fulfill({ status: 204 });
  }
  return json(route, { ...SESSION, theme: api.theme });
}

function collections(api: FakeApi, route: Route, handle: string | undefined) {
  if (route.request().method() === "POST") {
    const created = route.request().postDataJSON() as FakeCollection;
    api.collections.push({ ...created, can_create: true, can_delete: true });
    return json(route, created, 201);
  }
  if (!handle) return json(route, { collections: api.collections });
  const found = api.collections.find((c) => c.handle === handle);
  return found ? json(route, found) : refuse(route, 404, "Not found");
}

// Someone else saves the entry, as another person or an AI client would.
export function saveElsewhere(api: FakeApi, data: Data) {
  const found = api.entries[0] as FakeEntry;
  keep(api, found, { data: { ...found.data, ...data } });
}

// A save makes the next revision.
function keep(api: FakeApi, entry: FakeEntry, change: Partial<FakeEntry>) {
  api.revisions.set(entry.revision ?? 1, entry.data);
  Object.assign(entry, change, { revision: (entry.revision ?? 1) + 1 });
  entry.has_unpublished_changes = !!entry.published_revision;
  api.revisions.set(entry.revision as number, entry.data);
}

function save(api: FakeApi, route: Route, entry: FakeEntry) {
  if (api.failSaves) return refuse(route, api.failSaves, "The server refused the draft.");
  const { revision, data, slug } = route.request().postDataJSON();
  if (revision && revision !== entry.revision) return refuse(route, 409, "The entry changed.");
  keep(api, entry, { data: { ...entry.data, ...data }, slug });
  return json(route, entry);
}

// The workflow and the history of one entry, under its path.
function workflow(api: FakeApi, route: Route, entry: FakeEntry, [action, number, sub]: string[]) {
  const revisionData = () => api.revisions.get(Number(number)) ?? {};
  if (action === "publish") {
    if (route.request().postDataJSON().revision !== entry.revision) {
      return refuse(route, 409, "The entry changed.");
    }
    Object.assign(entry, { status: "published", published_revision: entry.revision });
    entry.has_unpublished_changes = false;
    return json(route, entry);
  }
  const steps: Record<string, string> = {
    submit: "in_review",
    return: "draft",
    unpublish: "draft",
    archive: "archived",
    unarchive: "draft",
  };
  const next = steps[action ?? ""];
  if (next) {
    Object.assign(entry, { status: next }, next === "in_review" ? {} : { published_revision: undefined });
    return json(route, entry);
  }
  if (action === "autosave") {
    api.revisions.set(99, route.request().postDataJSON().data);
    return json(route, { number: 99 });
  }
  if (sub === "restore") {
    keep(api, entry, { data: revisionData() });
    return json(route, entry);
  }
  if (sub === "diff") {
    const before = revisionData().title;
    return json(route, { changes: [{ pointer: "/data/title", from: before, to: entry.data.title }] });
  }
  const list = [...api.revisions.keys()].sort((a, b) => b - a);
  return json(route, {
    revisions: list.map((n) => ({
      number: n,
      reason: "update",
      author_kind: "user",
      created_at: "2026-12-14T09:00:00Z",
    })),
    page: {},
  });
}

// The filters the admin sends: each field of the object either equals a value, is among some, or
// contains a text, without regard to case.
type Condition = string | { contains?: string; in?: string[] };

function matches(entry: FakeEntry, field: string, condition: Condition) {
  const stored = ["id", "status", "slug"].includes(field) ? entry[field as "id"] : entry.data[field];
  if (typeof condition === "string") return stored === condition;
  if (condition.in) return condition.in.includes(String(stored));
  return String(stored)
    .toLowerCase()
    .includes((condition.contains ?? "").toLowerCase());
}

function filtered(entries: FakeEntry[], url: string) {
  const filter = new URL(url).searchParams.get("filter");
  if (!filter) return entries;
  const conditions = Object.entries(JSON.parse(filter) as Record<string, Condition>);
  return entries.filter((e) => conditions.every(([field, condition]) => matches(e, field, condition)));
}

function entries(api: FakeApi, route: Route, [id, ...rest]: string[]) {
  const request = route.request();
  const method = request.method();
  if (rest[0] === "preview") return json(route, { url: "/preview/abc", expires_at: "2030-01-01T00:00:00Z" });
  if (!id && method === "GET")
    return json(route, { entries: filtered(api.entries, request.url()), page: {} });
  if (!id) {
    const created = { ...entryOf(""), ...request.postDataJSON(), id: `e${api.entries.length + 1}` };
    api.entries.push(created);
    return json(route, created, 201);
  }
  const found = api.entries.find((e) => e.id === id);
  if (!found) return refuse(route, 404, "Not found");
  if (rest.length) return workflow(api, route, found, rest);
  if (method === "DELETE") {
    api.entries = api.entries.filter((e) => e !== found);
    return route.fulfill({ status: 204 });
  }
  return method === "PUT" ? save(api, route, found) : json(route, found);
}

function embeds(api: FakeApi, route: Route, handle: string | undefined) {
  const request = route.request();
  if (handle === "video") {
    const url = new URL(request.url()).searchParams.get("url") ?? "";
    if (!url.startsWith("https://vimeo.com/")) return refuse(route, 422, "No provider has it.");
    const enabled = api.embeds.includes("vimeo");
    return json(route, { provider: "Vimeo", page: url, enabled, ...(enabled ? { title: "Our tour" } : {}) });
  }
  if (request.method() === "PUT") api.embeds = request.postDataJSON().providers;
  const providers = [
    { name: "youtube", title: "YouTube" },
    { name: "vimeo", title: "Vimeo" },
  ];
  return json(route, { providers: providers.map((p) => ({ ...p, enabled: api.embeds.includes(p.name) })) });
}

function redirects(api: FakeApi, route: Route, id: string | undefined) {
  const request = route.request();
  if (request.method() === "DELETE") {
    api.redirects = api.redirects.filter((r) => r.id !== id);
    return route.fulfill({ status: 204 });
  }
  if (request.method() === "GET") return json(route, { redirects: api.redirects });
  const given = request.postDataJSON() as FakeRedirect;
  if (!given.to.startsWith("/") || given.to.startsWith("//")) {
    return refuse(route, 422, "Both addresses must be paths of this site.");
  }
  const added = { ...given, id: `manual-${api.redirects.length + 1}`, automatic: false };
  api.redirects.push(added);
  return json(route, added, 201);
}

function settings(api: FakeApi, route: Route) {
  if (route.request().method() === "PUT") api.settings = route.request().postDataJSON();
  return json(route, api.settings);
}

function help(api: FakeApi, route: Route, [, key, tour]: (string | undefined)[]) {
  const request = route.request();
  if (key === "tours" && request.method() === "PUT") api.toursSeen.push(`tour.${tour}`);
  if (key === "tours" && request.method() === "DELETE") {
    api.toursSeen = api.toursSeen.filter((t) => t !== `tour.${tour}`);
  }
  if (key === "tours") return route.fulfill({ status: 204 });
  return json(route, { locale: "en", entries: api.help, seen: api.toursSeen });
}

// No agent has visited: the agent traffic screen (ADR 0085). The specs of that
// section answer for it themselves.
const NO_AGENT_TRAFFIC = {
  agents: [],
  traffic: [],
  checking: true,
  days: 7,
  settings: { default_policy: "allow", default_rate: 60, retention_days: 30 },
};

// The admin routes this fake does not serve: not found, but for the section that is always asked for.
function notHere(route: Route, handle: string | undefined, method: string) {
  if (handle === "agent-traffic" && method === "GET") return json(route, NO_AGENT_TRAFFIC);
  return refuse(route, 404, "Not found");
}

// The media library: its files, their uploads, the libraries and the smart collections.
// The settings of the site.
const SITE_ROUTES: Record<string, (api: FakeApi, route: Route, handle?: string) => unknown> = {
  seo: settings,
  embeds,
  redirects,
};

const FILE_ROUTES = /^(assets|uploads|asset-libraries|asset-searches)$/;

function files(api: FakeApi, route: Route, [root, handle, sub]: (string | undefined)[]) {
  if (root?.startsWith("asset-")) return shelves(api.shelves, route, handle);
  return media(api.assets, route, [root, handle, sub]);
}

function answer(api: FakeApi, route: Route) {
  const request = route.request();
  const method = request.method();
  const [root, handle, sub, ...rest] = new URL(request.url()).pathname.split("/").slice(3);
  // What helps people edit together (locks, templates, ADR 0080) is not content, and is not here: the
  // specs that test it answer for it (the help is served here). Opening an entry still writes nothing to the content.
  if (root === "admin" && handle !== "help") return notHere(route, handle, method);
  if (method !== "GET") api.writes.push(`${method} ${new URL(request.url()).pathname.slice(7)}`);
  if (root === "session") return session(api, route);
  if (!api.signedIn) return refuse(route, 401, "no session");
  if (method !== "GET" && request.headers()["x-csrf-token"] !== SESSION.csrf_token) {
    return refuse(route, 403, "no CSRF value");
  }
  if (root && FILE_ROUTES.test(root)) return files(api, route, [root, handle, sub]);
  if (root === "admin" && handle === "help") return help(api, route, [handle, sub, rest[0]]);
  const site = root && SITE_ROUTES[root];
  if (site) return site(api, route, handle);
  if (sub === "entries") return entries(api, route, rest);
  return collections(api, route, handle);
}

export async function fakeApi(page: Page, initial: Partial<FakeApi> = {}): Promise<FakeApi> {
  const api: FakeApi = {
    signedIn: true,
    collections: [ARTICLES],
    entries: [],
    writes: [],
    failSaves: 0,
    revisions: new Map(),
    assets: [photoOf("a1", "harbour.png")],
    shelves: newShelves(),
    help: SHIPPED_HELP,
    toursSeen: ["tour.first-article"],
    settings: {
      title: "",
      description: "",
      details: "",
      llms_txt: true,
      content_signals: { search: "yes", ai_input: "", ai_train: "no" },
    },
    embeds: [],
    redirects: [{ id: "moved-1", from: "/old", to: "/articles/first", status: 301, automatic: true }],
    ...initial,
  };
  await page.route("**/api/v1/**", (route) => answer(api, route));
  // A site with one language; the specs of languages answer for themselves (ADR 0091).
  await page.route("**/api/v1/locales", (route) => route.fulfill({ json: { default: "en", others: [] } }));
  await page.route("**/media/**", (route) => route.fulfill({ contentType: "image/png", body: PIXEL }));
  await page.route("**/preview/abc", (route) =>
    route.fulfill({ contentType: "text/html", body: "<!doctype html><title>p</title><main>page</main>" }),
  );
  return api;
}
