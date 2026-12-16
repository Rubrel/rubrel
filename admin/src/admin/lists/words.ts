import { format, type Values } from "../../i18n";

// The words of the lists and the home screen, a catalog fetched with them: the shell does not carry them.
export const en = {
  "home.title": "Home",
  "home.morning": "Good morning, {name}. Here is where your work stands.",
  "home.afternoon": "Good afternoon, {name}. Here is where your work stands.",
  "home.evening": "Good evening, {name}. Here is where your work stands.",
  "home.recent": "Recent work",
  "home.drafts": "Drafts in progress",
  "home.review": "Awaiting review",
  "home.scheduled": "Scheduled",
  "home.noReview": "Nothing waits for a review.",
  "home.noDrafts": "No draft in progress.",
  "home.create": "Start writing",
  "home.newIn": "New entry in {name}",
  "home.first": "Nothing is written yet. Three steps to a first page:",
  "home.step.collection": "Make a collection: one kind of content, such as articles.",
  "home.step.entry": "Add an entry and write it in the block editor.",
  "home.step.publish": "Publish it: it appears on your site.",
  "home.empty": "No collection is open to you yet.",
  "collections.title": "Collections",
  "collections.hint": "Each collection holds one kind of content.",
  "collections.count": "{count} collections",
  "collections.terms": "Terms",
  "collections.first": "Make the first collection",
  "collections.empty": "No collections yet. A collection holds one kind of content, such as articles.",
  "entries.count": "{count} entries",
  "entries.one": "1 entry",
  "entries.more": "Load more",
  "entries.fields": "Edit fields",
  "entries.order": "Order",
  "entries.actions": "Actions",
  "entries.trash": "Delete",
  "entries.trashNamed": "Delete {entry}",
  "entries.menu": "Actions for {entry}",
  "entries.empty": "No entries yet. Add the first with “New entry”.",
  "entries.emptyRead": "No entries yet.",
  "entries.first": "Write the first entry",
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
  "entries.another": "Create and add another",
  "status.draft": "Draft",
  "status.published": "Published",
  "status.in_review": "In review",
  "status.scheduled": "Scheduled",
  "status.archived": "Archived",
};

export type ListKey = keyof typeof en;

export const l = (key: ListKey, values?: Values) => format(en[key], values);

const STATUSES: Record<string, ListKey> = {
  draft: "status.draft",
  in_review: "status.in_review",
  scheduled: "status.scheduled",
  published: "status.published",
  archived: "status.archived",
};

export const statusName = (status?: string) => {
  const key = status && STATUSES[status];
  return key ? l(key) : (status ?? "");
};
