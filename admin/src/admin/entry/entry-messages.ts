import { format, type Values } from "../../i18n";

// The words of the entry form, a catalog of their own so that only an open entry carries them.
const en = {
  "field.required": "{field} (required)",
  "field.kept": "{field} cannot be edited here; it is kept as it is.",
  "choice.none": "None",
  "field.loading": "Loading…",
  "media.choose": "Choose a file for {field}",
  "media.choose.image": "Choose an image for {field}",
  "media.remove": "Remove {name}",
  "media.unknown": "A file that is no longer in the library",
  "color.pick": "Pick a colour for {field}",
  "json.invalid": "This is not valid JSON yet, so it is not saved.",
  "link.url": "Address",
  "link.label": "Text of the link",
  "geo.lat": "Latitude",
  "geo.lng": "Longitude",
  "repeater.item": "{field}, item {number}",
  "repeater.add": "Add an item to {field}",
  "repeater.up": "Move item {number} up",
  "repeater.down": "Move item {number} down",
  "repeater.remove": "Remove item {number}",
  "trash.title": "Delete {entry}?",
  "trash.unused": "No other entry points to it.",
  "trash.used": "Used in {count} other entries. Their references to it will point to nothing.",
  "used.title": "Used in",
  "used.none": "No other entry points to it.",
  "used.count": "Used in {count} other entries.",
  "used.others": "{count} more that you may not see.",
  "trash.cancel": "Cancel",
  "trash.confirm": "Delete",
  "trash.anyway": "Delete anyway",
};

export const m = (key: keyof typeof en, values?: Values) => format(en[key], values);
