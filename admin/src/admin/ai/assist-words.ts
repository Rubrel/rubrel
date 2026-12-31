import { format, type Values } from "../../i18n";

// The words of the suggestions of AI next to an entry or a file (ADR 0099), fetched with them.
export const en = {
  title: "⁂ AI suggestions",
  help: "Nothing changes until you approve a suggestion.",
  "ask.image.alt": "Suggest alternative text",
  "ask.entry.summary": "Suggest a summary for search engines",
  "suggested.image.alt": "Suggested alternative text",
  "suggested.entry.summary": "Suggested summary for search engines",
  "applied.image.alt": "⁂ AI wrote the alternative text.",
  "applied.entry.summary": "⁂ AI wrote the summary for search engines.",
  now: "Now",
  empty: "Empty",
  by: "Suggested by {provider}",
  approve: "Use this text",
  reject: "Dismiss",
  waiting: "Waiting for the model…",
  failed: "The last request failed. {reason}",
  mark: "⁂ Written by AI: {on}",
  "on.seo": "summary for search engines",
  "mark.remove": "I rewrote it",
};

export type AssistWord = keyof typeof en;

export const a = (key: AssistWord, values?: Values) => format(en[key], values);
