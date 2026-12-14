import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { setCsrf } from "../api";
import { CHUNK_SIZE, upload } from "./upload";

// Spec: F-MED-01, ADR-0049: resumable upload from the admin.

type Call = { method: string; url: string; headers: Record<string, string> };

const reply = (status: number, headers: Record<string, string> = {}, body?: string) =>
  new Response(status === 204 ? null : (body ?? ""), { status, headers });

// A server holding one upload: it records the calls and answers from a script.
function server(script: (call: Call, size: number) => Response | Error) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
    const call = { method: init.method ?? "", url, headers: init.headers as Record<string, string> };
    calls.push(call);
    const answer = script(call, (init.body as Blob | undefined)?.size ?? 0);
    if (answer instanceof Error) throw answer;
    return answer;
  });
  return calls;
}

const stored = new Map<string, string>();

beforeEach(() => {
  stored.clear();
  vi.stubGlobal("window", { location: { href: "https://site.example/admin/" } });
  vi.stubGlobal("sessionStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => void stored.set(key, value),
    removeItem: (key: string) => void stored.delete(key),
  });
  setCsrf("csrf-value");
  vi.useFakeTimers();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const file = (size: number) => new File([new Uint8Array(size)], "été.png", { type: "image/png" });

const created = () => reply(201, { Location: "http://internal:8080/api/v1/uploads/abc" });

const accept = (call: Call, size: number, total: number) => {
  if (call.method === "POST") return created();
  const offset = Number(call.headers["Upload-Offset"]) + size;
  return reply(204, {
    "Upload-Offset": String(offset),
    ...(offset === total ? { "Rubrel-Asset-Id": "asset-1" } : {}),
  });
};

describe("upload", () => {
  it("sends the file in chunks, with the session's CSRF value", async () => {
    const total = CHUNK_SIZE + 10;
    const calls = server((call, size) => accept(call, size, total));
    const progress: number[] = [];
    await expect(upload(file(total), (sent) => progress.push(sent))).resolves.toBe("asset-1");
    expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual([
      "POST /api/v1/uploads/",
      "PATCH /api/v1/uploads/abc",
      "PATCH /api/v1/uploads/abc",
    ]);
    expect(calls.every((c) => c.headers["X-CSRF-Token"] === "csrf-value")).toBe(true);
    expect(progress).toEqual([CHUNK_SIZE, total]);
    expect(stored.size).toBe(0);
  });

  it("resumes from what the server holds after a failure", async () => {
    let failed = false;
    const calls = server((call, size) => {
      if (call.method === "HEAD") return reply(200, { "Upload-Offset": "4" });
      if (call.method === "PATCH" && !failed) {
        failed = true;
        return new TypeError("network down");
      }
      return accept(call, size, 10);
    });
    const done = upload(file(10));
    await vi.advanceTimersByTimeAsync(1000);
    await expect(done).resolves.toBe("asset-1");
    expect(calls.map((c) => c.method)).toEqual(["POST", "PATCH", "HEAD", "PATCH"]);
    expect(calls[3]?.headers["Upload-Offset"]).toBe("4");
  });

  it("starts again when the server no longer knows the upload", async () => {
    const source = file(10);
    stored.set(`rubrel.upload.${source.name}.10.${source.lastModified}`, "/api/v1/uploads/gone");
    const calls = server((call, size) => (call.method === "HEAD" ? reply(404) : accept(call, size, 10)));
    await expect(upload(source)).resolves.toBe("asset-1");
    expect(calls.map((c) => c.method)).toEqual(["HEAD", "POST", "PATCH"]);
  });

  it("gives the server's reason and does not insist on a refused file", async () => {
    const calls = server((call) =>
      call.method === "POST"
        ? created()
        : reply(415, {}, "ERR_UNSUPPORTED_TYPE: this file type is not accepted\n"),
    );
    await expect(upload(file(10))).rejects.toThrow("this file type is not accepted");
    expect(calls).toHaveLength(2);
    expect(stored.size).toBe(0);
  });

  it("gives up after its retries", async () => {
    const calls = server(() => reply(503));
    const done = expect(upload(file(10))).rejects.toMatchObject({ status: 503 });
    await vi.advanceTimersByTimeAsync(10_000);
    await done;
    expect(calls).toHaveLength(4);
  });
});
