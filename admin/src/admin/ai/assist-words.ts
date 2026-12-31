import { format, type Values } from "../../i18n";

// The words of the suggestions of AI next to an entry or a file (ADR 0099), fetched with them.
export const en = {
  title: "⁂ AI suggestions",
  help: "Nothing changes until you approve a suggestion.",
  "ask.image.alt": "Suggest alternative text",
  "ask.entry.summary": "Suggest a summary for search engines",
  "ask.entry.title": "Suggest a title",
  "ask.entry.terms": "Suggest terms",
  "ask.entry.translation": "Translate the texts into the language of this entry",
  "ask.entry.proofreading": "Proofread the texts",
  "suggested.image.alt": "Suggested alternative text",
  "suggested.entry.summary": "Suggested summary for search engines",
  "suggested.entry.title": "Suggested title",
  "suggested.entry.terms": "Suggested terms to add",
  "suggested.entry.translation": "Suggested translation",
  "suggested.entry.proofreading": "Suggested corrections",
  "applied.image.alt": "⁂ AI wrote the alternative text.",
  now: "Now",
  empty: "Empty",
  by: "Suggested by {provider}",
  approve: "Use this text",
  "approve.all": "Use these texts",
  "approve.terms": "Add these terms",
  same: "No change to suggest.",
  reject: "Dismiss",
  waiting: "Waiting for the model…",
  failed: "The last request failed. {reason}",
  mark: "⁂ Written by AI: {on}",
  "on.seo.description": "summary for search engines",
  "on.title": "title",
  "mark.remove": "I rewrote it",
};

export type AssistWord = keyof typeof en;

export const a = (key: AssistWord, values?: Values) => format(en[key], values);
