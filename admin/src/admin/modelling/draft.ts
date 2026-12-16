import type { Blueprint, Field, Model } from "../model";

// Spec: F-CONT-05, F-CONT-09, ADR-0050: the model being edited. A stored field remembers the key it
// had, so that a new key moves its data rather than losing it.

export type DraftField = Omit<Field, "fields"> & { uid: number; was?: string; fields?: DraftField[] };
export type DraftBlueprint = Omit<Blueprint, "fields"> & { fields: DraftField[] };
export type Migration = { op: "rename" | "drop" | "fill"; field: string; to?: string };

let last = 0;
export const newUid = () => ++last;

const open = (field: Field): DraftField => ({
  ...field,
  uid: newUid(),
  was: field.key,
  fields: field.fields?.map(open),
});

export const draftOf = (model: Model): DraftBlueprint[] =>
  model.blueprints.map((b) => ({ ...b, fields: b.fields.map(open) }));

function close(draft: DraftField): Field {
  const field: Field & Partial<Pick<DraftField, "uid" | "was">> = {
    ...draft,
    fields: draft.fields?.map(close),
  };
  delete field.uid;
  delete field.was;
  if (!field.fields) delete field.fields;
  return field;
}

export const modelOf = (blueprints: DraftBlueprint[], extra?: Model["extra"]): Model => ({
  blueprints: blueprints.map((b) => ({ ...b, fields: b.fields.map(close) })),
  ...(extra ? { extra } : {}),
});

// The renames of a list of fields, the deepest first: each path still names its parents by their old
// keys when the server applies it.
function renames(fields: DraftField[], parent: string[]): Migration[] {
  return fields.flatMap((field) => {
    const path = [...parent, field.was ?? field.key ?? ""];
    const own: Migration[] =
      field.was && field.key && field.was !== field.key
        ? [{ op: "rename", field: path.join("."), to: field.key }]
        : [];
    return [...renames(field.fields ?? [], path), ...own];
  });
}

export function renamesOf(blueprints: DraftBlueprint[]): Migration[] {
  const all = blueprints.flatMap((b) => renames(b.fields, []));
  return [...new Map(all.map((op) => [`${op.field}>${op.to}`, op])).values()];
}

export const move = <T>(list: T[], at: number, by: number) => {
  const next = [...list];
  next.splice(at + by, 0, ...next.splice(at, 1));
  return next;
};

export const optionsText = (options: Field["options"] = []) =>
  options.map((o) => (o.label ? `${o.value} | ${o.label}` : o.value)).join("\n");

export const optionsOf = (text: string) =>
  text
    .split("\n")
    .map((line) => line.split("|").map((part) => part.trim()))
    .filter(([value]) => value)
    .map(([value = "", label]) => (label ? { value, label } : { value }));
