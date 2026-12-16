import { format, type Values } from "../../i18n";

// The help's own words: the hint and tooltip buttons, the tour and the screen that overrides the help.
// The help texts themselves are served (ADR 0079). English by default (ADR 0036).
export const en = {
  "tip.label": "About {field}",
  "tour.label": "Guided tour: {step} of {total}",
  "tour.step": "Step {step} of {total}",
  "tour.next": "Next",
  "tour.back": "Back",
  "tour.skip": "Skip the tour",
  "tour.done": "Done",
  "tour.escape": "Escape closes the tour.",
  "help.screen.title": "Help texts",
  "help.screen.intro":
    "Write over the help the product ships, per key and language. A level left empty keeps the shipped text. Help is plain text.",
  "help.screen.locale": "Language",
  "help.screen.filter": "Find a key",
  "help.screen.kind": "Show",
  "help.screen.all": "All keys",
  "help.screen.changed": "Changed by this site",
  "help.screen.none": "No key matches.",
  "help.screen.edit": "Edit {key}",
  "help.screen.title.edit": "Edit {key}",
  "help.screen.hint": "Hint",
  "help.screen.tooltip": "Tooltip",
  "help.screen.panel": "Panel",
  "help.screen.steps": "Tour steps",
  "help.screen.step.title": "Step {n}: title",
  "help.screen.step.target": "Step {n}: part of the screen",
  "help.screen.step.body": "Step {n}: text",
  "help.screen.step.add": "Add a step",
  "help.screen.step.remove": "Remove step {n}",
  "help.screen.shipped": "Shipped text: {text}",
  "help.screen.change": "Edit",
  "help.screen.save": "Save",
  "help.screen.reset": "Reset to the shipped text",
  "help.screen.reset.confirm": "Give {key} its shipped text back?",
  "help.screen.cancel": "Cancel",
  "help.screen.source": "From {source}",
  "help.screen.orphan": "Nothing declares this key any more. You can only reset it.",
  "help.screen.changed.badge": "Changed",
};

export type HelpKey = keyof typeof en;

export const h = (key: HelpKey, values?: Values) => format(en[key], values);
