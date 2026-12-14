import { describe, expect, it } from "vitest";
import { demoServer } from "../demo-theme/server";
import { handle } from "./serve";
import type { ThemeServer, View } from "./types";

// Spec: ADR-0039 (NDJSON protocol), ADR-0038 (errors the handler maps).
const view = (template: string, fields: Record<string, unknown> = {}): View => ({
  theme: { name: "demo", version: "0.1.0" },
  template,
  locale: "en",
  mode: "public",
  nonce: "n",
  site: { defaultLocale: "en" },
  entry: {
    id: "e1",
    collection: "articles",
    slug: "s",
    locale: "en",
    status: "published",
    schemaVersion: 1,
    url: "/s",
    fields,
    createdAt: "",
    updatedAt: "",
  },
});

const doc = (content: unknown[]) => ({ type: "doc", content });

describe("renderer protocol", () => {
  it("renders an entry with its title and every block document", () => {
    const out = JSON.parse(
      handle(
        demoServer,
        JSON.stringify({
          id: 7,
          view: view("entry", {
            title: "Earth <b>",
            body: doc([{ type: "hero", attrs: { headline: "Hi" } }]),
          }),
        }),
      ),
    );
    expect(out.id).toBe(7);
    expect(out.page.head.title).toBe("Earth <b>");
    expect(out.page.body).toBe(
      '<main><article class="rubrel-content"><h1>Earth &lt;b&gt;</h1><section class="hero" data-full-width="false"><h2>Hi</h2></section></article></main>',
    );
  });

  it("answers pings, unknown templates and bad lines", () => {
    expect(JSON.parse(handle(demoServer, '{"id": 3, "ping": true}'))).toEqual({ id: 3, pong: true });
    expect(JSON.parse(handle(demoServer, JSON.stringify({ id: 4, view: view("archive") }))).error.kind).toBe(
      "template",
    );
    expect(JSON.parse(handle(demoServer, "not json")).error.kind).toBe("protocol");
    expect(
      JSON.parse(handle(demoServer, JSON.stringify({ id: 5, view: view("home") }))).page.head.title,
    ).toBe("Rubrel");
  });

  it("names the block that failed", () => {
    const broken: ThemeServer = {
      ...demoServer,
      components: {
        hero: () => {
          throw new Error("boom");
        },
      },
    };
    const out = JSON.parse(
      handle(
        broken,
        JSON.stringify({
          id: 1,
          view: view("entry", { body: doc([{ type: "paragraph" }, { type: "hero", attrs: { id: "b9" } }]) }),
        }),
      ),
    );
    expect(out.error).toMatchObject({ kind: "block", blockId: "b9", blockType: "hero" });
  });

  it("reports a template that fails outside any block", () => {
    const broken: ThemeServer = {
      ...demoServer,
      templates: {
        entry: {
          Body: () => {
            throw new Error("template bug");
          },
        },
      },
    };
    expect(JSON.parse(handle(broken, JSON.stringify({ id: 2, view: view("entry") }))).error).toMatchObject({
      kind: "render",
    });
  });
});
