import { setCatalog } from ".";
import { en } from "./en";

// The language of the interface: the one chosen in this browser, else the first of the browser's own
// that the admin has, else English (ADR 0036, 0103).

export const LANGUAGES = { en: "English", fr: "Français" };
export type Language = keyof typeof LANGUAGES;

const KEY = "rubrel:language";
const known = (tag = "") => {
  const language = tag.slice(0, 2).toLowerCase();
  return language in LANGUAGES && !/^[a-z]/i.test(tag.slice(2)) ? (language as Language) : undefined;
};

// Storage may be refused by the browser: the choice then lasts as long as nothing asks for it.
function chosen(): Language | undefined {
  try {
    return known(localStorage.getItem(KEY) ?? "");
  } catch {
    return undefined;
  }
}

export function choose(language: Language): void {
  localStorage.setItem(KEY, language);
}

export function preferred(): Language {
  return chosen() ?? navigator.languages.map(known).find(Boolean) ?? "en";
}

// Sets the language up before any screen is loaded, so that what a module writes once is right too.
// Without its catalog, the interface stays in English and says so.
export async function loadLanguage(): Promise<void> {
  const language = preferred();
  // The reader's own variant decides how dates are written: fr-CA or en-GB.
  const tag = navigator.languages.find((tag) => known(tag) === language) ?? language;
  if (language === "en") return setCatalog(en, tag);
  try {
    const [{ speakFrench }, { signingIn }, { ai }, { content }] = await Promise.all([
      import("./fr"),
      import("./signing-in-fr"),
      import("./ai-fr"),
      import("./content-fr"),
    ]);
    speakFrench(tag, signingIn, ai, content);
    document.documentElement.lang = language;
  } catch {
    // English.
  }
}
