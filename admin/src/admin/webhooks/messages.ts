import { format, type Values } from "../../i18n";

// The webhooks screen (ADR 0077): a catalog of its own, loaded with it. English by default (ADR 0036).
export const en = {
  "webhooks.title": "Webhooks",
  "webhooks.intro":
    "A webhook tells another system, with a signed request, when content changes. It carries identifiers only: the receiver reads the content from the API with its own token.",
  "webhooks.off": "Webhooks cannot be created here: the server has no secret key (RUBREL_SECRET_KEY).",
  "webhooks.empty": "No webhook yet.",
  "webhooks.new": "New webhook",
  "webhooks.edit": "Edit webhook",
  "webhooks.change": "Edit",
  "webhooks.actions": "Actions",
  "webhooks.name": "Name",
  "webhooks.url": "Receiver URL",
  "webhooks.url.help":
    "Addresses on the server's own network are refused, as are redirects. The operator can allow some by configuration.",
  "webhooks.events": "Events",
  "webhooks.events.help": "Saving an entry is one event per save: ask for it only if the receiver needs it.",
  "webhooks.collections": "Collections",
  "webhooks.collections.help": "Handles separated by commas. Empty means every collection.",
  "webhooks.enabled": "Enabled",
  "webhooks.save": "Save webhook",
  "webhooks.create": "Create webhook",
  "webhooks.cancel": "Cancel",
  "webhooks.status": "Status",
  "webhooks.status.on": "Enabled",
  "webhooks.status.off": "Disabled",
  "webhooks.edit.label": "Edit {name}",
  "webhooks.test": "Send a test",
  "webhooks.test.label": "Send a test to {name}",
  "webhooks.tested": "A test was queued. See the log in a few seconds.",
  "webhooks.log": "Log",
  "webhooks.log.label": "Show the log of {name}",
  "webhooks.log.title": "Deliveries of {name}",
  "webhooks.log.empty": "Nothing was sent yet.",
  "webhooks.log.when": "Queued",
  "webhooks.log.event": "Event",
  "webhooks.log.state": "State",
  "webhooks.log.answer": "Answer",
  "webhooks.state.pending": "Waiting, attempt {n}",
  "webhooks.state.delivered": "Delivered",
  "webhooks.state.failed": "Given up",
  "webhooks.rotate": "New secret",
  "webhooks.rotate.label": "Make a new secret for {name}",
  "webhooks.rotate.confirm": "The old secret of {name} stops working at once. Make a new one?",
  "webhooks.delete": "Delete",
  "webhooks.delete.label": "Delete {name}",
  "webhooks.delete.confirm": "Delete {name} and its log?",
  "webhooks.secret.title": "Signing secret",
  "webhooks.secret.help":
    "The receiver checks every request with it. It is shown only now: keep it where the receiver can read it.",
};

export type WebhookKey = keyof typeof en;

export const m = (key: WebhookKey, values?: Values) => format(en[key], values);
