import { Button } from "@/components/ui/button";
import { format } from "../../i18n";
import { choose, LANGUAGES, preferred, type Language } from "../../i18n/language";
import { mayLeave } from "../router";

// Spec: F-I18N-01, ADR 0103: the language of the admin, a choice of this browser. The page is loaded
// again, because every module already loaded has its words.

const en = {
  label: "Interface language",
  help: "Kept in this browser. It does not change the languages of the site.",
};

async function use(language: Language) {
  if (!(await mayLeave())) return;
  choose(language);
  location.reload();
}

export default function LanguageChoice() {
  const current = preferred();
  return (
    <section aria-labelledby="interface-language" className="flex flex-col items-start gap-2">
      <h2 id="interface-language">{format(en.label)}</h2>
      <div className="flex gap-2">
        {(Object.keys(LANGUAGES) as Language[]).map((language) => (
          <Button
            key={language}
            type="button"
            variant={language === current ? "secondary" : "outline"}
            aria-pressed={language === current}
            lang={language}
            onClick={() => void use(language)}
          >
            {LANGUAGES[language]}
          </Button>
        ))}
      </div>
      <p className="text-xs text-muted-foreground">{format(en.help)}</p>
    </section>
  );
}
