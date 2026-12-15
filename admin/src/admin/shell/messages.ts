import { format, type Values } from "../../i18n";
import type { Route } from "../router";

// The words of the command palette and of the help, a catalog of their own: none of it is in the
// shell's chunk. English by default (ADR 0036).
export const en = {
  "tools.search": "Search",
  "tools.help": "Help",
  "palette.label": "Command palette",
  "palette.input": "Search content, screens and actions",
  "palette.close": "Close",
  "palette.empty": "Nothing matches.",
  "palette.searching": "Searching…",
  "palette.failed": "Some results could not be loaded.",
  "palette.found": "Results: {count}",
  "palette.go": "Go to",
  "palette.actions": "Actions",
  "palette.content": "Content",
  "palette.open": "Open {name}",
  "palette.newEntry": "New entry in {name}",
  "palette.fields": "Edit the fields of {name}",
  "palette.fieldSets": "Field sets",
  "palette.upload": "Upload media",
  "palette.shortcuts": "Keyboard shortcuts and help",
  "palette.file": "Media file",
  "palette.thisEntry": "This entry",
  "palette.working": "Working…",
  "palette.done": "Done: {title}.",
  "palette.unsaved": "Nothing was done: save your changes first.",
  "palette.confirm": "{title}: are you sure?",
  "palette.confirmYes": "Confirm",
  "palette.cancel": "Cancel",
  "help.title": "Help",
  "help.close": "Close",
  "help.screen": "About this screen",
  "help.shortcuts": "Keyboard shortcuts",
  "help.anywhere": "Anywhere in the admin",
  "help.palette": "Search and commands (inside text, adds a link)",
  "help.help": "This help (inside the editor's text, the editor's shortcuts)",
  "help.results": "In the command palette",
  "help.results.move": "Move between results",
  "help.results.run": "Open the result",
  "help.results.close": "Close",
  "help.collections":
    "A collection is one kind of content, such as articles or pages. Open one to see and write its entries.",
  "help.newCollection":
    "Name the kind of content. It starts with a title and a body; you can change its fields later.",
  "help.entries":
    "The entries of this collection, last modified first. A draft is visible here only; publishing it puts it online.",
  "help.entry":
    "What you write is saved as you type, as a draft. Publish puts it online. In the text, type / to add a block.",
  "help.fields":
    "The fields every entry of this collection has. A change that would lose stored content is refused until you say what becomes of it.",
  "help.menus":
    "The menus of the site. A theme shows each by its handle; open one to arrange its links and publish it.",
  "help.globals":
    "What every page shares, such as a footer text. Publishing it changes every page that shows it.",
  "help.fieldSets": "A field set is a group of fields that several collections share.",
  "help.media":
    "The files of the site. Drop files to upload them, and open one to set its alternative text, rights and focal point.",
  "help.seo": "What the site tells search engines and AI agents, and the addresses that redirect.",
  "help.users": "The people who can sign in, their roles and their access tokens.",
  "help.roles": "A role says what its people may read, write and publish, collection by collection.",
  "help.audit": "Who signed in, published or changed what, and when.",
  "help.webhooks":
    "The systems told with a signed request when content changes, and the log of what was sent.",
  "help.profile": "Your sign-in methods, tokens and sessions.",
};

export type ShellKey = keyof typeof en;

export const s = (key: ShellKey, values?: Values) => format(en[key], values);

// The help key of a screen (`help.<screen>`), what a site will one day override (F-AIDE-02).
export const helpKey = (route: Route): ShellKey =>
  `help.${route.screen === "access" ? route.page : route.screen === "site" ? `${route.kind}s` : route.screen}` as ShellKey;
