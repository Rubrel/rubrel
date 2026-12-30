import { format, type Values } from "../../i18n";

// The words of the AI providers screen (ADR 0098, ADR 0099), fetched with it. English by default (ADR 0036).
export const en = {
  intro:
    "AI is off until you add a provider and agree to what may be sent to it. AI only ever suggests: a person approves each change, and nothing is published by itself.",
  empty: "No AI provider. This site sends nothing to any AI service.",
  noKeys:
    "API keys cannot be stored here: the server has no secret key (RUBREL_SECRET_KEY). The operator can still give one in the environment.",
  new: "Add a provider",
  edit: "Edit",
  "edit.label": "Edit {name}",
  "edit.title": "Edit {name}",
  name: "Name",
  kind: "Protocol",
  "kind.help": "OpenAI-compatible also covers Mistral and local servers such as Ollama or vLLM.",
  address: "Address",
  "address.help":
    "Changing the protocol or the address forgets the API key and the agreement. A server on your own network must first be allowed by the operator.",
  model: "Model",
  "model.help": "The model used unless a task names another. The connection test lists the names.",
  create: "Add provider",
  save: "Save provider",
  cancel: "Cancel",
  "state.on": "On",
  "state.off": "Off",
  key: "API key",
  "key.none": "None",
  "key.stored": "Stored",
  "key.hint": "Stored, ends in {hint}",
  "key.environment": "Given by the operator",
  "key.set": "Set the key",
  "key.set.label": "Set the key of {name}",
  "key.title": "API key of {name}",
  "key.help": "Stored encrypted, for this address only. It is never shown again.",
  "key.save": "Save key",
  "key.remove": "Remove the key",
  "key.remove.label": "Remove the key of {name}",
  "key.remove.confirm": "Remove the stored API key of {name}?",
  consent: "Agreement",
  "consent.none": "Not given: nothing is sent.",
  "consent.given": "{classes}. Given by {who} on {when}.",
  "consent.someone": "a former account",
  "consent.give": "Agree and turn on",
  "consent.review": "Review and agree",
  "consent.review.label": "Review and agree to what may be sent to {name}",
  "consent.change": "Change",
  "consent.change.label": "Change what may be sent to {name}",
  "consent.title": "What may be sent to {name}",
  "consent.text":
    "When someone asks for a suggestion, the data it needs is sent to {address}. Choose what this site may send there:",
  "consent.never":
    "Accounts, e-mail addresses, tokens and the audit log are never sent. Your content may itself name people: make sure your contract with the provider allows it.",
  "consent.revoke": "Turn off",
  "consent.revoke.label": "Turn off {name} and withdraw the agreement",
  "class.text": "Text of entries",
  "class.media": "Files of the media library",
  test: "Test the connection",
  "test.label": "Test the connection to {name}",
  tested: "{name} answered. Models: {models}.",
  "tested.none": "{name} answered, and lists no model.",
  delete: "Delete",
  "delete.label": "Delete {name}",
  "delete.confirm": "Delete {name} and its API key? The record of the agreement is kept.",
};

export type ProviderWord = keyof typeof en;

export const p = (key: ProviderWord, values?: Values) => format(en[key], values);
