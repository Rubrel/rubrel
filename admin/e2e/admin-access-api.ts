import type { Page, Route } from "@playwright/test";

// The account routes of the admin (ADR 0052), kept in memory, over the ones of admin-api.ts. The Go
// tests cover the real ones.

const AT = "2026-12-14T09:00:00Z";

const account = (id: string, name: string, roles: string[]) => ({
  id,
  name,
  email: `${name.toLowerCase()}@example.com`,
  agent: false,
  disabled_at: null as string | null,
  created_at: AT,
  roles,
  signed_up: true,
  invited_until: null,
});

const role = (handle: string, name: string, more = {}) => ({
  handle,
  name,
  for_agents: false,
  version: 1,
  grants: [{ permission: "terms:tags.read", scope: "all" }],
  field_rules: [],
  unrestricted: false,
  default: true,
  accounts: 1,
  second_factor: null as boolean | null,
  needs_second_factor: false,
  ...more,
});

export type FakeAccess = {
  // The bodies of the writes received, by "METHOD path".
  writes: { route: string; body: unknown }[];
  // The next write asks for a confirmation of identity.
  stale: boolean;
  queries: string[];
  // The second factor of every account (ADR 0096).
  factor: { since: string | null; recovery_codes: number; required: boolean };
  // Whether the site has passwords, and when the one of every account was set (ADR 0097).
  passwords: boolean;
  chosenAt: string | null;
  // The name of the sign-in provider, and the links of every account to it (ADR 0097).
  sso: string;
  identities: { id: string; issuer: string; email: string; last_used_at: string | null }[];
};

const state = () => ({
  users: [account("u1", "Ada", ["technical_admin"]), account("u2", "Grace", ["editor"])],
  roles: [
    role("technical_admin", "Technical administrator", {
      unrestricted: true,
      grants: [],
      needs_second_factor: true,
    }),
    role("editor", "Editor"),
    role("ai_agent", "AI agent", { for_agents: true }),
  ],
  tokens: [
    {
      id: "t1",
      kind: "pat",
      name: "Laptop",
      prefix: "rbl_pat_abcd",
      expires_at: "2030-01-01T00:00:00Z",
      revoked_at: null as string | null,
      last_used_at: AT,
    },
  ],
  sessions: [
    { id: "s1", current: true, user_agent: "This browser", address: "192.0.2.1", created_at: AT },
    { id: "s2", current: false, user_agent: "Old phone", address: "192.0.2.2", created_at: AT },
  ].map((s) => ({ ...s, last_seen_at: AT })),
});

type State = ReturnType<typeof state>;

const line = (id: number, action: string, outcome: string) => ({
  id,
  at: AT,
  actor_kind: "user",
  actor_id: "u1",
  actor_name: "Ada",
  action,
  target: "u2",
  target_name: "Grace",
  address: "192.0.2.1",
  detail: { outcome },
});

function auditPage(query: URLSearchParams) {
  if (query.get("before")) return { lines: [line(1, "session.signIn", "")], next: 0 };
  return { lines: [line(3, "accounts.disable", "refused"), line(2, "roles.assign", "")], next: 2 };
}

const PASSKEYS = [{ id: "p1", name: "Laptop key", created_at: AT, last_used_at: null }];

// An authenticator app is added with a code, and comes with recovery codes.
const APP = {
  secret: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
  uri: "otpauth://totp/Rubrel:ada%40example.com?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Rubrel",
};

function secondFactor(api: FakeAccess, route: Route, path: string) {
  const request = route.request();
  if (request.method() === "GET") return route.fulfill({ json: api.factor });
  if (path === "second-factor") return route.fulfill({ json: APP });
  api.writes.push({ route: `${request.method()} ${path}`, body: request.postDataJSON() });
  if (request.method() === "DELETE") {
    api.factor.since = null;
    return route.fulfill({ status: 204 });
  }
  if (path === "second-factor/confirm") {
    if (request.postDataJSON().code !== "123456")
      return route.fulfill({ status: 403, json: { detail: "This code was not accepted." } });
    api.factor = { ...api.factor, since: AT, recovery_codes: 10 };
  }
  return route.fulfill({ json: { recovery_codes: ["rbi_first", "rbi_second"] } });
}

function read(data: State, url: URL, [root, id, sub]: string[]) {
  if (root === "audit") return auditPage(url.searchParams);
  if (root === "roles") return { roles: data.roles };
  if (sub === "tokens") return { tokens: data.tokens };
  if (sub === "sessions") return { sessions: data.sessions };
  if (sub === "passkeys") return { passkeys: PASSKEYS };
  if (!id) return { users: data.users };
  return data.users.find((u) => u.id === (id === "me" ? "u1" : id));
}

function write(data: State, method: string, [root, id, sub]: string[]) {
  if (root === "tokens" && method === "POST") return { secret: "rbl_pat_shownonce", token: data.tokens[0] };
  if (root === "users" && (sub === "code" || !id)) return { id: "u3", code: "rbi_shownonce" };
  if (root === "users" && sub === "disable") {
    const found = data.users.find((u) => u.id === id);
    if (found) found.disabled_at = AT;
  }
  if (root === "roles") return data.roles[1];
  return undefined;
}

// The options a real authenticator accepts; what it answers is not verified here.
const CHALLENGE = "c2VydmVyLWNoYWxsZW5nZS1ieXRlcw";

const CREATION = {
  rp: { name: "Rubrel", id: "localhost" },
  user: { id: "dTE", name: "ada@example.com", displayName: "Ada" },
  challenge: CHALLENGE,
  pubKeyCredParams: [{ type: "public-key", alg: -7 }],
  authenticatorSelection: { residentKey: "required", userVerification: "required" },
};

const REQUEST = { challenge: CHALLENGE, rpId: "localhost", userVerification: "required" };

function passkeys(api: FakeAccess, route: Route, path: string) {
  const request = route.request();
  if (path.endsWith("options")) {
    const options = path.startsWith("passkeys") ? CREATION : REQUEST;
    return route.fulfill({ json: { ceremony: "handle", options } });
  }
  api.writes.push({ route: `${request.method()} ${path}`, body: request.postDataJSON() });
  if (path === "reauth/passkey") api.stale = false;
  if (path === "passkeys") return route.fulfill({ json: { recovery_codes: ["rbi_first", "rbi_second"] } });
  return route.fulfill({ status: 204 });
}

// The password of an account, one's own, and the switch of the site (ADR 0097).
function passwords(api: FakeAccess, route: Route, path: string) {
  const request = route.request();
  const method = request.method();
  if (method === "GET") return route.fulfill({ json: { since: api.chosenAt } });
  api.writes.push({ route: `${method} ${path}`, body: request.postDataJSON() });
  if (path === "sign-in") api.passwords = request.postDataJSON().passwords;
  else api.chosenAt = method === "PUT" ? AT : null;
  return route.fulfill({ status: 204 });
}

// The links to the sign-in provider. A trip there starts here, and the tests bring the answer back.
function identities(api: FakeAccess, route: Route, path: string) {
  const request = route.request();
  if (request.method() === "GET") return route.fulfill({ json: { identities: api.identities } });
  api.writes.push({ route: `${request.method()} ${path}`, body: request.postDataJSON() });
  if (path === "sso/start")
    return route.fulfill({ json: { url: "https://id.example.test/authorize?state=link.s", handle: "h" } });
  api.identities = path === "sso" ? [LINK] : [];
  return route.fulfill({ status: 204 });
}

export const LINK = {
  id: "i1",
  issuer: "https://id.example.test",
  email: "ada@acme.test",
  last_used_at: null,
};

const CREDENTIALS = [
  [/^(sso(\/start)?|users\/\w+\/identities.*)$/, identities],
  [/^(second-factor|recovery-codes|users\/\w+\/second-factor)/, secondFactor],
  [/^(sign-in|password|users\/\w+\/password)$/, passwords],
] as const;

function answer(api: FakeAccess, data: State, route: Route) {
  const request = route.request();
  const method = request.method();
  const url = new URL(request.url());
  const path = url.pathname.split("/").slice(4);
  if (url.pathname.endsWith("/auth/methods"))
    return route.fulfill({ json: { passkeys: true, passwords: api.passwords, sso: api.sso } });
  // The ceremonies; removing a passkey is an ordinary write.
  if (method === "POST" && /^(passkeys?|reauth\/passkey)(\/|$)/.test(path.join("/"))) {
    return passkeys(api, route, path.join("/"));
  }
  if (url.pathname.endsWith("/auth/invitation")) {
    return route.fulfill({ json: { token: "good-token" } });
  }
  const credentials = CREDENTIALS.find(([pattern]) => pattern.test(path.join("/")))?.[1];
  if (credentials && (method === "GET" || !api.stale)) return credentials(api, route, path.join("/"));
  if (method === "GET") {
    api.queries.push(url.search);
    const body = read(data, url, path);
    return body ? route.fulfill({ json: body }) : route.fulfill({ status: 404, json: { detail: "no" } });
  }
  if (path[0] === "reauth") {
    if (path[1]) api.writes.push({ route: `POST reauth/${path[1]}`, body: request.postDataJSON() });
    api.stale = false;
    return route.fulfill({ status: 204 });
  }
  if (api.stale) {
    return route.fulfill({
      status: 403,
      headers: { "Rubrel-Reauthenticate": "required" },
      json: { detail: "Confirm your identity to do this." },
    });
  }
  api.writes.push({ route: `${method} ${path.join("/")}`, body: request.postDataJSON() });
  const body = write(data, method, path);
  return body ? route.fulfill({ json: body }) : route.fulfill({ status: 204 });
}

export async function fakeAccess(page: Page): Promise<FakeAccess> {
  const api: FakeAccess = {
    writes: [],
    stale: false,
    queries: [],
    factor: { since: null, recovery_codes: 0, required: false },
    passwords: false,
    chosenAt: null,
    sso: "",
    identities: [],
  };
  const data = state();
  const handle = (route: Route) => answer(api, data, route);
  await page.route("**/api/v1/admin/**", handle);
  await page.route("**/api/v1/auth/**", handle);
  return api;
}
