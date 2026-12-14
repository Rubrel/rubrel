import { format, type Values } from "../i18n";

// The words of the "Search and agents" screen, in a catalog fetched with it. The settings' own words
// come from their JSON Schema.
export const en = {
  "seo.title": "Search and agents",
  "seo.save": "Save settings",
  "seo.saved": "Settings saved.",
  "signal.none": "No preference",
  "signal.yes": "Allowed",
  "signal.no": "Refused",
  "redirects.title": "Redirects",
  "redirects.help":
    "An old address of the site sends visitors to a new one. Renaming a published entry adds one by itself.",
  "redirects.empty": "No redirect yet.",
  "redirects.from": "Old address",
  "redirects.from.help": "A path of this site, such as /old-page.",
  "redirects.to": "New address",
  "redirects.to.help": "A path of this site. Other sites are refused.",
  "redirects.status": "Kind",
  "redirects.301": "Permanent (301)",
  "redirects.302": "Temporary (302)",
  "redirects.origin": "Made by",
  "redirects.automatic": "A renamed entry",
  "redirects.manual": "A person",
  "redirects.add": "Add redirect",
  "redirects.action": "Action",
  "redirects.delete": "Delete",
  "redirects.deleteFrom": "Delete the redirect from {from}",
};

export type SeoKey = keyof typeof en;

export const t = (key: SeoKey, values?: Values) => format(en[key], values);
