import { format, type Values } from "../../i18n";

// The words of libraries, smart collections and near-duplicates, apart from the browser's own, which
// the editor's picker also loads.
export const en = {
  "library.label": "Library",
  "library.all": "All libraries",
  "library.upload": "Files you add go to {name}.",
  "library.uploadDefault": "Files you add go to the main library.",
  "library.manage": "Manage libraries",
  "library.expiring": "Files whose rights have ended or end within 30 days: {count}.",
  "library.expiring.more": "Files whose rights have ended or end within 30 days: more than {count}.",
  "library.expiring.show": "Show them",
  "collection.label": "Smart collection",
  "collection.none": "None",
  "collection.name": "Name of the collection",
  "collection.save": "Save this search",
  "collection.delete": "Delete this collection",
  "collection.saved": "Collection saved.",
  "libraries.title": "Media libraries",
  "libraries.back": "All files",
  "libraries.new": "New library",
  "libraries.edit": "Library to change",
  "libraries.name": "Name",
  "libraries.handle": "Handle",
  "libraries.handle.help":
    "Lowercase letters, digits and hyphens. It names the library in the API and does not change.",
  "libraries.fields": "Metadata fields",
  "libraries.fields.help": "Each file of this library carries these fields.",
  "libraries.save": "Save library",
  "libraries.saved": "Saved.",
  "libraries.delete": "Delete library",
  "libraries.delete.confirm": "Delete the library {name}? Only an empty library can be deleted.",
  "libraries.denied": "Your role cannot change media libraries.",
  "filing.title": "Library and metadata",
  "filing.move": "Move to this library",
  "filing.save": "Save metadata",
  "filing.saved": "Saved.",
  "similar.title": "Similar images",
  "similar.help": "Images that look like this one without being the same file: resized or re-encoded copies.",
  "similar.none": "No similar image.",
} as const;

export type LibraryMessageKey = keyof typeof en;

export const lm = (key: LibraryMessageKey, values?: Values): string => format(en[key], values);
