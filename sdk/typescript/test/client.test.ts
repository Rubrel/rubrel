// Spec: ADR-0005, ADR-0095: the client sends what the OpenAPI document describes, on a real HTTP server.
import assert from "node:assert/strict";
import { createServer, type IncomingMessage, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { after, before, test } from "node:test";
import { createClient, RubrelError, type Entry } from "../src/index.ts";

interface Seen {
  method: string | undefined;
  url: string | undefined;
  headers: IncomingMessage["headers"];
  body: string;
}

let server: Server;
let baseUrl: string;
let seen: Seen;
let answer: { status: number; type: string; body: string };

before(async () => {
  server = createServer((request, response) => {
    let body = "";
    request.on("data", (chunk) => (body += chunk));
    request.on("end", () => {
      seen = { method: request.method, url: request.url, headers: request.headers, body };
      response.writeHead(answer.status, { "Content-Type": answer.type }).end(answer.body);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  baseUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}/`;
});
after(() => server.close());

const json = (value: unknown, status = 200) => {
  answer = { status, type: "application/json", body: JSON.stringify(value) };
};

test("a read puts its inputs in the path and the query, with the token", async () => {
  json({ entries: [], page: {} });
  const rubrel = createClient({ baseUrl, token: "secret" });
  const page = await rubrel.listEntries({ collection: "a/b", "page[size]": 5, filter: '{"title":"é&"}' });
  assert.deepEqual(page.entries, []);
  assert.equal(seen.method, "GET");
  const url = new URL(seen.url ?? "", baseUrl);
  assert.equal(url.pathname, "/api/v1/collections/a%2Fb/entries");
  assert.deepEqual(
    [...url.searchParams],
    [
      ["filter", '{"title":"é&"}'],
      ["page[size]", "5"],
    ],
  );
  assert.equal(seen.headers.authorization, "Bearer secret");
  assert.equal(seen.headers["content-type"], undefined);
});

test("a write sends its body, and a client without a token sends none", async () => {
  json({ id: "1", slug: "hello" }, 201);
  const entry: Entry = await createClient({ baseUrl }).createEntry({
    collection: "articles",
    body: { slug: "hello", data: { title: "Hello" } },
  });
  assert.equal(entry.slug, "hello");
  assert.equal(seen.headers["content-type"], "application/json");
  assert.equal(seen.headers.authorization, undefined);
  assert.deepEqual(JSON.parse(seen.body), { slug: "hello", data: { title: "Hello" } });
});

test("an operation that answers nothing resolves to undefined", async () => {
  answer = { status: 204, type: "text/plain", body: "" };
  const done = await createClient({ baseUrl }).deleteEntry({
    collection: "articles",
    id: "1",
    confirm: "references",
  });
  assert.equal(done, undefined);
  assert.equal(seen.url, "/api/v1/collections/articles/entries/1?confirm=references");
});

test("a refusal is an error that carries the problem", async () => {
  const problem = { type: "t", title: "Not found", status: 404, code: "not_found" };
  answer = { status: 404, type: "application/problem+json", body: JSON.stringify(problem) };
  const rubrel = createClient({ baseUrl });
  await assert.rejects(rubrel.getCollection({ collection: "nope" }), (error) => {
    assert.ok(error instanceof RubrelError);
    assert.equal(error.status, 404);
    assert.equal(error.problem?.code, "not_found");
    assert.equal(error.message, "Not found");
    return true;
  });
  // A proxy in front of the site answers in its own words, or cuts the answer.
  for (const other of [
    { status: 502, type: "text/html", body: "<h1>Bad gateway</h1>" },
    { status: 502, type: "application/problem+json", body: "{" },
  ]) {
    answer = other;
    await assert.rejects(rubrel.listCollections(), {
      name: "RubrelError",
      message: "HTTP 502",
      problem: undefined,
    });
  }
});

test("an input that would name another address is refused before anything is sent", async () => {
  const rubrel = createClient({ baseUrl, fetch: () => assert.fail("a request was sent") });
  for (const id of ["", ".", ".."]) {
    await assert.rejects(rubrel.getEntry({ collection: "articles", id }), TypeError);
  }
  // @ts-expect-error a collection needs its handle: the types say so, and so does the client.
  await assert.rejects(rubrel.getCollection({}), TypeError);
});

test("a request can be given up", async () => {
  json({ collections: [] });
  const options = { signal: AbortSignal.abort() };
  await assert.rejects(createClient({ baseUrl }).listCollections({}, options), { name: "AbortError" });
});
