import { m, type ModelKey } from "./messages";

// The field types an administrator chooses from (F-CONT-04).
export const TYPES = [
  "text",
  "textarea",
  "richtext",
  "number",
  "boolean",
  "date",
  "datetime",
  "select",
  "reference",
  "media",
  "link",
  "color",
  "geolocation",
  "group",
  "repeater",
  "blocks",
  "json",
] as const;

export const typeName = (type: string) => m(`type.${type}` as ModelKey);
