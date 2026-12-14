import type { Node as PMNode } from "@tiptap/pm/model";
import { t } from "../i18n";
import { CLASS_NAME } from "./style-attrs";

// The rules of the Advanced section's fields (ADR 0042, docs/specs/Block-styles.md section 4): the
// same patterns the published page checks again.

export const ANCHOR = /^[a-z][a-z0-9-]{0,59}$/;
export const MAX_CLASSES = 4;

// The other blocks of the page that already use the anchor.
export function anchorTaken(doc: PMNode, anchor: string, pos: number): boolean {
  let taken = false;
  doc.descendants((node, at) => {
    if (at !== pos && node.attrs.anchor === anchor) taken = true;
    return !taken;
  });
  return taken;
}

// The message for a value that cannot be written, or null when it can.
export function anchorProblem(value: string, taken: boolean): string | null {
  if (value !== "" && !ANCHOR.test(value)) return t("editor.advanced.anchor.invalid");
  return taken ? t("editor.advanced.anchor.taken") : null;
}

// The classes of a field, normalised (one space, no duplicate), and the problem if there is one.
export function parseClasses(value: string): { classes: string; problem: string | null } {
  const names = [...new Set(value.split(/\s+/).filter(Boolean))];
  const bad = names.find((name) => !CLASS_NAME.test(name) || name.startsWith("rubrel-"));
  const problem =
    bad !== undefined
      ? t("editor.advanced.classes.invalid", { name: bad })
      : names.length > MAX_CLASSES
        ? t("editor.advanced.classes.many", { max: String(MAX_CLASSES) })
        : null;
  return { classes: names.join(" "), problem };
}
