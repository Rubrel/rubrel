import { format, type Values } from "../i18n";

// The words of the site settings screens (general, AI usage, redirects), in a catalog fetched with them.
// The settings' own words come from their JSON Schema.
export const en = {
  "general.title": "General",
  "general.intro":
    "What the site is called and says of itself, in search results, in llms.txt and in the title of its home page, and the languages it is written in.",
  "general.site": "Site",
  "general.save": "Save general settings",
  "general.saved": "General settings saved.",
  "embeds.title": "Embedded videos",
  "embeds.help":
    "The sites whose videos can be played on your pages. Nothing is asked of them before a visitor starts a video; from then on they know the visitor's address. A video of a site that is off is shown as a link.",
  "embeds.save": "Save embedded videos",
  "embeds.saved": "Embedded videos saved.",
  "ai.title": "AI usage",
  "ai.intro":
    "What the site tells AI agents: a llms.txt file that lists its pages, and the uses of its content that it allows. These are wishes that well-behaved agents follow; the policy that turns an agent away is on the agent traffic screen.",
  "ai.save": "Save AI usage",
  "ai.saved": "AI usage saved.",
  "signal.none": "No preference",
  "signal.yes": "Allowed",
  "signal.no": "Refused",
  "redirects.title": "Redirects",
  "redirects.help":
    "An old address of the site sends visitors, and search engines, to a new one. Renaming a published entry adds one by itself.",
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
