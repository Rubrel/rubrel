import schema from "../../../../core/seo/settings.schema.json";
import { localizeSchema } from "../../i18n";
import { request } from "../api";
import { fieldOf } from "../scalar";

// Spec: F-SEO-02, ADR-0051: what the site says of itself. The server holds one object for all of it and
// replaces it whole, while the admin shows it on several screens: each screen saves its own keys over a
// fresh read, so that saving one never loses what another saved.

export type Settings = Record<string, unknown> & { content_signals: Record<string, string> };

export const properties = localizeSchema(schema.properties);

export const fieldFor = (key: "title" | "description" | "details" | "llms_txt") =>
  fieldOf(key, properties[key]);

export const getSettings = () => request<Settings>("GET", "/seo/settings");

export async function saveSettings(patch: Partial<Settings>) {
  const now = await getSettings();
  return request<Settings>("PUT", "/seo/settings", { ...now, ...patch });
}
