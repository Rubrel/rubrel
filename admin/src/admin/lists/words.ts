import { format, type Values } from "../../i18n";

// The words of the lists and the home screen, a catalog fetched with them: the shell does not carry them.
export const en = {
  "home.title": "Home",
  "home.hint": "Where your work stands.",
  "home.recent": "Recent work",
  "home.review": "Awaiting review",
  "home.noReview": "Nothing waits for a review.",
  "home.links": "Quick links",
  "home.empty": "Nothing is written yet. Make a collection, then add its first entry.",
  "collections.title": "Collections",
  "collections.hint": "Each collection holds one kind of content.",
  "collections.count": "{count} collections",
  "collections.terms": "Terms",
  "collections.empty": "No collections yet. A collection holds one kind of content, such as articles.",
  "entries.count": "{count} entries",
  "entries.more": "Load more",
  "entries.fields": "Edit fields",
  "entries.order": "Order",
  "entries.actions": "Actions",
  "entries.trash": "Delete",
  "entries.trashNamed": "Delete {entry}",
  "entries.menu": "Actions for {entry}",
  "entries.deleted": "{entry} was moved to the trash.",
  "entries.empty": "No entries yet. Add the first with “New entry”.",
  "entries.emptyRead": "No entries yet.",
  "entries.search": "Find an entry",
  "entries.filters": "Status",
  "entries.all": "All",
  "entries.published": "Published",
  "entries.drafts": "Drafts",
  "entries.none": "No entry matches.",
  "entries.title": "Title",
  "entries.status": "Status",
  "entries.updated": "Modified",
  "entries.online": "Unpublished changes",
  "entries.advanced": "Advanced",
  "entries.cancel": "Cancel",
  "status.draft": "Draft",
  "status.published": "Published",
  "status.in_review": "In review",
  "status.scheduled": "Scheduled",
  "status.archived": "Archived",
};

export type ListKey = keyof typeof en;

export const l = (key: ListKey, values?: Values) => format(en[key], values);
