import { describe, expect, it } from "vitest";
import seo from "../../../core/content/seo.schema.json";
import starters from "../admin/collection-starters.json";
import settings from "../../../core/seo/settings.schema.json";
import { ai } from "./ai-fr";
import { content } from "./content-fr";
import { en } from "./en";
import { messages as screens } from "./fr-admin";
import { editor } from "./fr-editor";
import { schemas as fields } from "./fr-schemas";
import { scan } from "./scan";
import { signingIn } from "./signing-in-fr";

// Spec: F-I18N-01, ADR 0036, 0103: the admin in French.

// In several files, that translate nothing twice.
const isSchema = ([key]: [string, string]) => key.startsWith("schema:");
const messages: Record<string, string> = {
  ...screens,
  ...signingIn,
  ...ai,
  ...Object.fromEntries(Object.entries(content).filter((entry) => !isSchema(entry))),
};
const schemas: Record<string, string> = {
  ...fields,
  ...Object.fromEntries(Object.entries(content).filter(isSchema)),
};

const sources = import.meta.glob(["../**/*.{ts,tsx}", "!../**/*.test.*", "!./scan.ts"], {
  eager: true,
  query: "?raw",
  import: "default",
}) as Record<string, string>;
const blocks = import.meta.glob("../../../core/blocks/schemas/*.json", { eager: true, import: "default" });

const placeholders = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort();

// French puts a no-break space before these signs, or a line may start with one.
const loose = (text: string) => / [:;!?»%]|« /.test(text);

function textsOf(schema: unknown, found = new Set<string>()): Set<string> {
  JSON.stringify(schema, (key, value: unknown) => {
    if (["title", "description", "x-rubrel-group"].includes(key) && typeof value === "string")
      found.add(value);
    if (key === "x-rubrel-titles") Object.values(value as object).forEach((title) => found.add(title));
    return value;
  });
  return found;
}

describe("the French of the admin", () => {
  const found = scan(sources);
  // The ready-made fields of a collection are a file, which the server's tests read as well.
  JSON.stringify(starters, (key, value: unknown) => {
    if (["name", "about", "label"].includes(key))
      found.messages.set(String(value), "collection-starters.json");
    return value;
  });

  it("reads every message from the source", () => {
    expect(found.messages.size).toBeGreaterThan(800);
    expect(found.unresolved).toEqual([]);
  });

  it("translates every message, and nothing else", () => {
    const missing = [...found.messages].filter(([text]) => !messages[text]);
    expect(missing, "add them to fr-admin.ts, signing-in-fr.ts, ai-fr.ts or content-fr.ts").toEqual([]);
    expect(Object.keys(messages).filter((text) => !found.messages.has(text))).toEqual([]);
  });

  it("translates a message in one file", () => {
    expect(Object.keys({ ...signingIn, ...ai }).filter((text) => screens[text])).toEqual([]);
    expect(Object.keys(ai).filter((text) => signingIn[text])).toEqual([]);
    const others: Record<string, string> = { ...screens, ...signingIn, ...ai, ...fields };
    expect(Object.keys(content).filter((text) => others[text])).toEqual([]);
  });

  it("translates what the core's schemas say, but for the formats of a layout", () => {
    const texts = [...textsOf([seo, settings.properties, Object.values(blocks)])];
    // The schema's own description names the spec: no screen shows it.
    const shown = texts.filter((text) => text !== seo.description && /[a-z]/i.test(text));
    expect(shown.filter((text) => !schemas[`schema:${text}`] && !messages[text])).toEqual([]);
    expect(Object.keys(schemas).filter((key) => !texts.includes(key.slice("schema:".length)))).toEqual([]);
  });

  it("keeps the placeholders and the spaces of French", () => {
    const pairs = [
      ...Object.entries(messages),
      ...Object.entries(schemas),
      ...Object.entries(en).map(([key, text]) => [text, editor[key as keyof typeof en]] as const),
    ];
    for (const [text, french] of pairs) {
      // A sentence may name the same person once where English does twice.
      expect(new Set(placeholders(french)), text).toEqual(new Set(placeholders(text)));
      expect(loose(french), french).toBe(false);
    }
  });
});
