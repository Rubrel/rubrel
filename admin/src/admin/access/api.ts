import { locale } from "../../i18n";
import { request } from "../api";
import { m } from "./messages";

// The account routes of the admin (ADR 0052). They answer signed-in people only.

export type Account = {
  id: string;
  email: string;
  name: string;
  agent: boolean;
  disabled_at: string | null;
  created_at: string;
  roles: string[];
  signed_up: boolean;
  invited_until: string | null;
};

export type Token = {
  id: string;
  kind: "pat" | "agt" | "pub";
  name: string;
  prefix: string;
  expires_at: string | null;
  revoked_at: string | null;
  last_used_at: string | null;
};

export type OpenSession = {
  id: string;
  current: boolean;
  user_agent: string;
  address: string;
  created_at: string;
  last_seen_at: string;
};

export type Grant = { permission: string; scope: "own" | "all" };
export type FieldRule = { collection: string; field: string; access: "hidden" | "read_only" };

export type Role = {
  handle: string;
  name: string;
  for_agents: boolean;
  version: number;
  grants: Grant[];
  field_rules: FieldRule[];
  unrestricted: boolean;
  default: boolean;
  accounts: number;
  // The choice made for the role, null when it follows the default, and what comes of it (ADR 0096).
  second_factor: boolean | null;
  needs_second_factor: boolean;
};

export type AuditLine = {
  id: number;
  at: string;
  actor_kind: string;
  actor_id: string;
  actor_name: string;
  action: string;
  target: string;
  target_name: string;
  address: string;
  detail: { outcome?: string } | null;
};

export const userPath = (id: string) => `/admin/users/${encodeURIComponent(id)}`;
export const rolePath = (handle: string) => `/admin/roles/${encodeURIComponent(handle)}`;

export const listUsers = () => request<{ users: Account[] }>("GET", "/admin/users").then((b) => b.users);
export const listRoles = () => request<{ roles: Role[] }>("GET", "/admin/roles").then((b) => b.roles);
export const getUser = (id: string) => request<Account>("GET", userPath(id));

export const dateTime = (value: string) => new Date(value).toLocaleString(locale);

export function statusOf(a: Account) {
  if (a.disabled_at) return m("users.status.disabled");
  if (a.invited_until) return m("users.status.invited");
  return a.signed_up || a.agent ? m("users.status.active") : m("users.status.pending");
}
