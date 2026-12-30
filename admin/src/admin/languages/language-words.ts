import { format, type Values } from "../../i18n";

// The words of the languages, in the chunks that show them.
const en = {
  "languages.title": "Languages",
  "languages.current": "{language}, shown",
  "languages.open": "Open the version in {language}",
  "languages.add": "Add a version in {language}",
  "languages.offline": "not online",
  "languages.outdated": "out of date",
  "languages.shared":
    "A field that is the same in every language is copied to the other versions when this one is saved.",
  "languages.default": "Default language",
  "languages.default.help": "A language tag such as en or fr. Its addresses have no language prefix.",
  "languages.others": "Other languages",
  "languages.others.help": "Tags separated by commas, such as fr, de. Their pages are under /fr, /de.",
  "languages.save": "Save languages",
  "languages.saved": "Languages saved.",
};

export const w = (key: keyof typeof en, values?: Values) => format(en[key], values);
