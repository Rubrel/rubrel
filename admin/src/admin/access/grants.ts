import type { FieldRule, Grant, Role } from "./api";

// The role editor works on maps, so that what it does not show (terms, a collection since removed) is
// kept as it was.

export type Action = "read" | "create" | "update" | "publish" | "delete" | "manage";

export const ENTRY_ACTIONS: Action[] = ["read", "create", "update", "publish", "delete"];

// The resources without a collection, and the actions each takes.
export const RESOURCES = [
  { name: "assets", actions: ["read", "create", "update", "delete"] },
  { name: "users", actions: ["read", "manage"] },
  { name: "settings", actions: ["read", "manage"] },
  { name: "schema", actions: ["manage"] },
  { name: "extensions", actions: ["manage"] },
  { name: "agents", actions: ["read", "manage"] },
  { name: "styles", actions: ["manage"] },
  { name: "audit", actions: ["read"] },
  { name: "webhooks", actions: ["manage"] },
  { name: "help", actions: ["manage"] },
  { name: "templates", actions: ["manage"] },
  { name: "imports", actions: ["manage"] },
  { name: "privacy", actions: ["manage"] },
] as const;

const PEOPLE_ONLY = [
  "users",
  "settings",
  "schema",
  "extensions",
  "styles",
  "audit",
  "webhooks",
  "help",
  "templates",
  "imports",
  "privacy",
];

// An agent never holds these (ADR 0013, ADR 0016); the server refuses them too.
export const allowedToAgents = (resource: string, action: Action) =>
  !PEOPLE_ONLY.includes(resource) && action !== "publish" && action !== "delete";

// Only what concerns one's own entries or files has an "own" scope.
export const hasOwn = (resource: string, action: Action) =>
  (resource.startsWith("entries:") || resource === "assets") && action !== "create";

export type Scopes = Record<string, Grant["scope"]>;
export type Rules = Record<string, FieldRule["access"]>;

export const scopesOf = (grants: Grant[]): Scopes =>
  Object.fromEntries(grants.map((g) => [g.permission, g.scope]));

export const rulesOf = (rules: FieldRule[]): Rules =>
  Object.fromEntries(rules.map((r) => [`${r.collection}/${r.field}`, r.access]));

export const grantsFrom = (scopes: Scopes): Grant[] =>
  Object.entries(scopes).map(([permission, scope]) => ({ permission, scope }));

export const fieldRulesFrom = (rules: Rules): FieldRule[] =>
  Object.entries(rules).map(([key, access]) => {
    const [collection = "", ...field] = key.split("/");
    return { collection, field: field.join("/"), access };
  });

// A map with one entry set, or removed when the value is empty.
export function setIn<V extends string>(
  map: Record<string, V>,
  key: string,
  value: string,
): Record<string, V> {
  const others = Object.entries(map).filter(([k]) => k !== key) as [string, V][];
  return Object.fromEntries(value ? [...others, [key, value as V]] : others);
}

export function toggle(list: string[], value: string, on: boolean) {
  return on ? [...list, value] : list.filter((v) => v !== value);
}

// The collections no role for people holds anything on: only the technical administrator, who holds
// everything, gets to them.
export function ungranted<C extends { handle: string }>(collections: C[], roles: Role[]): C[] {
  const people = roles.filter((r) => !r.unrestricted && !r.for_agents);
  return collections.filter(
    (c) => !people.some((r) => r.grants.some((g) => g.permission.startsWith(`entries:${c.handle}.`))),
  );
}
