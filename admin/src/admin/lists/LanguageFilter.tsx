import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { format } from "../../i18n";
import { allOf, languageName, type Locales } from "../languages/locales";

// Spec: F-I18N-01, ADR 0103: the entries of a collection in one language, on a site that has several.

export default function LanguageFilter(props: {
  locales: Locales;
  chosen: string;
  onChoose: (locale: string) => void;
}) {
  return (
    <NativeSelect
      className="max-w-xs"
      aria-label={format("Filter by language")}
      value={props.chosen}
      onChange={(e) => props.onChoose(e.target.value)}
    >
      <NativeSelectOption value="">{format("Any language")}</NativeSelectOption>
      {allOf(props.locales).map((locale) => (
        <NativeSelectOption key={locale} value={locale}>
          {languageName(locale)}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  );
}
