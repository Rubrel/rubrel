// The admin's calls to the server: the public REST API, with the session cookie and its CSRF value
// (ADR 0046). The token used to sign in is sent once and never kept.

export const API = "/api/v1";

export type Session = {
  user: { id: string; email: string; name: string };
  csrf_token: string;
  // The account needs a second factor and has none: it can only add one (ADR 0096).
  second_factor_due?: boolean;
  // The active theme's name, absent without one.
  theme?: string;
  permissions: {
    manage_schema: boolean;
    manage_styles: boolean;
    manage_settings: boolean;
    read_media: boolean;
    delete_media: boolean;
    read_users: boolean;
    read_audit: boolean;
    manage_webhooks: boolean;
    manage_imports: boolean;
    manage_help: boolean;
    manage_extensions: boolean;
    manage_templates: boolean;
  };
};

import type { Model } from "./model";

export type Collection = {
  handle: string;
  name: string;
  url_pattern?: string;
  icon?: string;
  sort: string;
  // Global content or a menu: one entry per locale (F-CONT-07).
  kind?: "global" | "menu";
  // A collection of terms others point to (F-CONT-06).
  classification?: boolean;
  // Its entries show related entries (ADR 0093).
  related?: boolean;
  schema?: unknown;
  schema_version?: number;
  // The fields of the schema; the definition is what whoever manages the schema edits.
  model?: Model;
  definition?: Model;
  read_only_fields?: string[];
  can_publish?: boolean;
  can_create?: boolean;
  can_delete?: boolean;
  // Sorted by hand or as a tree, and you may place every entry (ADR 0078).
  can_reorder?: boolean;
};

export type Entry = {
  id: string;
  slug?: string;
  locale?: string;
  // A translation whose source got new text after it (ADR 0103).
  outdated?: boolean;
  status?: string;
  data?: Record<string, unknown>;
  updated_at?: string;
  // Where the entry stands in the publication workflow (ADR 0044).
  revision?: number;
  published_revision?: number;
  publish_at?: string;
  unpublish_at?: string;
  has_unpublished_changes?: boolean;
};

export type FieldProblem = { pointer: string; detail: string };

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly fields: FieldProblem[] = [],
    // The server asks for a confirmation of identity first (ADR 0052).
    readonly reauth = false,
  ) {
    super(message);
  }
}

let csrf = "";
let ended: () => void = () => undefined;

// What the signed-in person may do that a screen needs to know before it asks the server.
export const may = { templates: false, settings: false };

export function setCsrf(value: string) {
  csrf = value;
}

// The headers a request that is not JSON, such as an upload, needs to pass the session's check.
export const csrfHeaders = (): Record<string, string> => (csrf ? { "X-CSRF-Token": csrf } : {});

export const sessionEnded = () => ended();

// Called when a request finds that the session has ended.
export function onSessionEnd(listener: () => void) {
  ended = listener;
}

type Problem = { title?: string; detail?: string; errors?: FieldProblem[] };

export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET" && csrf) headers["X-CSRF-Token"] = csrf;
  const response = await fetch(API + path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
  });
  if (response.ok) {
    return (response.status === 204 ? undefined : await response.json()) as T;
  }
  const problem = (await response.json().catch(() => ({}))) as Problem;
  if (response.status === 401 && path !== "/session") ended();
  const reauth = response.headers.has("Rubrel-Reauthenticate");
  const message = problem.detail || problem.title || response.statusText;
  throw new ApiError(response.status, message, problem.errors, reauth);
}

export const collectionPath = (handle: string) => `/collections/${encodeURIComponent(handle)}`;

export const entryPath = (handle: string, id: string) =>
  `${collectionPath(handle)}/entries/${encodeURIComponent(id)}`;

// The library behind the editor's media blocks. Named here, with the admin's shell, as a chunk that fetches
// another carries the list of its files.
export const mediaLibrary = () => import("./media/library-host");
