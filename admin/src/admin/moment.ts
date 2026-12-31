import { locale } from "../i18n";

// A moment, as the interface's language writes it.
export const moment = (at: string) =>
  new Date(at).toLocaleString(locale, { dateStyle: "medium", timeStyle: "short" });
