import { format, type Values } from "../../i18n";

// The words of what a list does to entries, fetched with a list.
const words = {
  "act.publish": "Publish",
  "act.unpublish": "Unpublish",
  "act.submit": "Send to review",
  "act.return": "Return to draft",
  "act.archive": "Archive",
  "act.unarchive": "Unarchive",
  "act.delete": "Delete",
  "done.publish": "Published: {what}.",
  "done.unpublish": "Unpublished: {what}.",
  "done.submit": "Sent to review: {what}.",
  "done.return": "Returned to draft: {what}.",
  "done.archive": "Archived: {what}.",
  "done.unarchive": "Restored to draft: {what}.",
  "done.delete": "Moved to the trash: {what}.",
  "ask.publish": "Publish {what}? It becomes visible to everyone.",
  "ask.unpublish": "Unpublish {what}? It disappears from the site.",
  "ask.archive": "Archive {what}? What is online goes offline.",
  "ask.delete": "Move {what} to the trash? The admin cannot bring it back.",
  "count.entries": "{count} entries",
  failed: "Not done for {count}:",
  "bulk.label": "Selected entries",
  "bulk.selected": "{count} selected",
  "bulk.clear": "Clear selection",
  "select.one": "Select {entry}",
  "select.all": "Select all entries shown",
  "row.status": "{status}: change the status of {entry}",
  "row.edit": "Edit",
  "row.quick": "Quick edit",
};

export type ActionKey = keyof typeof words;

export const a = (key: ActionKey, values?: Values) => format(words[key], values);
