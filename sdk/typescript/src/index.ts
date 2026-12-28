// The client of the Rubrel REST API (ADR 0095). The operations and their types are generated from the
// OpenAPI document; this file only sends what they describe, with fetch and no dependency.
import { operations, type Operations, type Problem } from "./generated.ts";

export type * from "./generated.ts";

export interface ClientOptions {
  /** Where the site is, such as https://www.example.com. */
  baseUrl: string;
  /** An API token. Keep one that reads drafts or writes on a server, never in a page sent to a browser. */
  token?: string;
  /** Replaces the global fetch: a proxy, a cache, a test. */
  fetch?: typeof fetch;
}

export interface RequestOptions {
  signal?: AbortSignal;
}

type OperationName = keyof Operations;

type Method<Input, Output> =
  Record<never, never> extends Input
    ? (input?: Input, options?: RequestOptions) => Promise<Output>
    : (input: Input, options?: RequestOptions) => Promise<Output>;

/** One method per operation of the API, named by its operationId. */
export type Client = {
  readonly [Name in OperationName]: Method<Operations[Name]["input"], Operations[Name]["output"]>;
};

/** An answer other than a success. `problem` is what the API said (RFC 9457); test its `code`. */
export class RubrelError extends Error {
  readonly status: number;
  readonly problem: Problem | undefined;

  constructor(status: number, problem: Problem | undefined) {
    super(problem ? [problem.title, problem.detail].filter(Boolean).join(": ") : `HTTP ${status}`);
    this.name = "RubrelError";
    this.status = status;
    this.problem = problem;
  }
}

/** Returns a client of the site at `baseUrl`. */
export function createClient(options: ClientOptions): Client {
  const client: Record<string, unknown> = {};
  for (const name of Object.keys(operations) as OperationName[]) {
    client[name] = (input?: Values, request?: RequestOptions) => send(options, name, input ?? {}, request);
  }
  return client as Client;
}

type Values = Record<string, unknown>;

async function send(client: ClientOptions, name: OperationName, input: Values, request?: RequestOptions) {
  const { method } = operations[name];
  const headers = new Headers({ Accept: "application/json, application/problem+json" });
  if (client.token) headers.set("Authorization", `Bearer ${client.token}`);
  const init: RequestInit = { method, headers };
  if (request?.signal) init.signal = request.signal;
  if (input.body !== undefined) {
    headers.set("Content-Type", "application/json");
    init.body = JSON.stringify(input.body);
  }
  const response = await (client.fetch ?? fetch)(address(client.baseUrl, name, input), init);
  if (!response.ok) throw new RubrelError(response.status, await problemOf(response));
  return response.status === 204 ? undefined : response.json();
}

function address(baseUrl: string, name: OperationName, input: Values): string {
  const { path, query }: { path: string; query: readonly string[] } = operations[name];
  const filled = path.replace(/\{(\w+)\}/g, (_, key: string) => segment(name, key, input[key]));
  const search = new URLSearchParams();
  for (const key of query) {
    if (input[key] !== undefined) search.set(key, String(input[key]));
  }
  return baseUrl.replace(/\/+$/, "") + filled + (search.size > 0 ? `?${search}` : "");
}

/** One segment of the path. An empty one, "." or ".." would name another address, so it is refused. */
function segment(name: string, key: string, value: unknown): string {
  const text = value === undefined || value === null ? "" : String(value);
  if (text === "" || text === "." || text === "..") throw new TypeError(`${name}: invalid ${key} "${text}"`);
  return encodeURIComponent(text);
}

/** The problem in a refused answer, undefined when a proxy or another server answered instead. */
async function problemOf(response: Response): Promise<Problem | undefined> {
  if (!response.headers.get("Content-Type")?.startsWith("application/problem+json")) return undefined;
  return response.json().catch(() => undefined) as Promise<Problem | undefined>;
}
