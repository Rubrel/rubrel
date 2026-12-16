import { format, type Values } from "../i18n";

// The words only the entry editor shows, so that the screens before it do not carry them.
const en = {
  "editor.publish": "Publish",
  "editor.readOnly": "Your role may read this content but not change it.",
  "editor.back": "Back to {collection}",
  "editor.unsupported":
    "This entry holds content this editor cannot show, so it is not opened: saving it here would lose it.",
  "save.saved": "Saved",
  "save.unsaved": "Unsaved changes",
  "save.saving": "Saving…",
  "save.failed": "Not saved",
  "save.retry": "Save again",
};

export const words = (key: keyof typeof en, values?: Values) => format(en[key], values);
