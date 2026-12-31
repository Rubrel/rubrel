import { locale } from "../../i18n";

// "2 hours ago" for a week, then the date; the full time is the tooltip.
const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400_000],
  ["hour", 3_600_000],
  ["minute", 60_000],
];

export function When({ at, now }: { at?: string; now: number }) {
  if (!at) return null;
  const date = new Date(at);
  const age = now - date.getTime();
  const [unit, size] = UNITS.find(([, size]) => age >= size) ?? (["minute", 60_000] as const);
  const text =
    age < 7 * 86_400_000
      ? new Intl.RelativeTimeFormat(locale, { numeric: "auto" }).format(-Math.floor(age / size), unit)
      : new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(date);
  return (
    <time dateTime={at} title={date.toLocaleString(locale)}>
      {text}
    </time>
  );
}
