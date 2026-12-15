import type { Entry } from "../api";
import { m } from "../messages";
import type { EntryShape } from "../model";

// What an entry is called in a list: its title, else its address, else "Untitled".
export const nameOf = (shape: EntryShape, entry: Entry) =>
  String((shape.title && entry.data?.[shape.title.key]) || entry.slug || m("entries.untitled"));
