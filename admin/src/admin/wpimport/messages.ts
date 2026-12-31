import { format, type Values } from "../../i18n";

// The WordPress import screen (ADR 0084): a catalog of its own, loaded with it. English by default (ADR 0036).
export const en = {
  "import.title": "Import from WordPress",
  "import.intro":
    "Bring a WordPress site in as drafts: nothing is published. Try it first: a dry run reads everything and lists what would happen, without writing anything.",
  "import.source": "Source",
  "import.source.file": "An export file (WXR)",
  "import.source.rest": "The site's REST API",
  "import.file": "Export file",
  "import.file.help": "A .xml file made by Tools, Export in WordPress. It must be no larger than {max}.",
  "import.url": "Site address",
  "import.url.help":
    "The public REST API of the site is read: drafts and private content need an export file. Only addresses the server may reach are fetched.",
  "import.options": "Options",
  "import.collections": "Create the collections that are missing",
  "import.redirects": "Redirect the old addresses to the new ones",
  "import.media": "Files",
  "import.media.referenced": "Only the files the content uses",
  "import.media.all": "Every file of the library",
  "import.media.none": "None",
  "import.dry": "Try it: dry run",
  "import.run": "Import as drafts",
  "import.running": "Importing: {phase}",
  "import.dry.done": "Dry run done: nothing was written.",
  "import.done": "Import done: every entry is a draft.",
  "import.failed": "The run failed: {error}",
  "import.interrupted": "The run was interrupted: {error}",
  "import.summary": "Summary",
  "import.kind": "What",
  "import.read": "Found at the source",
  "import.imported": "Imported",
  "import.existing": "Already there",
  "import.skipped": "Skipped",
  "import.rework": "To rework",
  "import.collections.title": "Collections",
  "import.collection": "{from} goes to {handle}: {action}",
  "import.lines": "What to rework by hand, and what was skipped",
  "import.lines.none": "Nothing to rework.",
  "import.lines.what": "Item",
  "import.lines.why": "Why",
  "import.lines.dropped": "{n} more lines are not shown.",
  "import.flagged": "Content with no equivalent",
  "import.authors": "Authors at the source (kept as text, no account is made)",
  "import.rework.tag": "To rework",
  "import.skipped.tag": "Skipped",
  "import.changed.tag": "Changed at the source",
};

export type ImportKey = keyof typeof en;

export const m = (key: ImportKey, values?: Values) => format(en[key], values);
