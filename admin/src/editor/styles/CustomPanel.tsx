import { useId, useState } from "react";
import { t } from "../../i18n";
import { isResponsive } from "./config";
import { customProblem, type CustomProblem } from "./custom";
import type { PanelProps } from "./panels";
import { CUSTOM } from "./rules";
import { BASE, withValue } from "./style";
import { FEATURES, type Feature } from "./supports";
import { formatValue, parseValue } from "./value";

// The Custom values panel (ADR 0042, docs/specs/Block-styles.md sections 4 and 6): a length or a
// colour of the author's own instead of a theme token, for the features the theme switches on
// (styles.json "custom"). Only an actor with `styles.manage` adds or changes one; anyone who may edit
// the entry can still reset it. The value is written only when it passes the same rules the server
// checks on save, and what is stored is its canonical form ("1.50rem" is "1.5rem").

// "spacing.padding.top" reads "Spacing padding top".
const featureName = (feature: Feature): string => {
  const words = feature
    .replace(/([A-Z])/g, " $1")
    .replaceAll(".", " ")
    .toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
};

const PROBLEMS: Record<CustomProblem, Parameters<typeof t>[0]> = {
  format: "editor.styles.custom.format",
  kind: "editor.styles.custom.kind",
  off: "editor.styles.custom.off",
  max: "editor.styles.custom.max",
};

export function CustomPanel({ config, supports, values, breakpoint, canManage, onChange }: PanelProps) {
  const id = useId();
  const editable = FEATURES.filter(
    (feature) =>
      CUSTOM[feature] &&
      supports.has(feature) &&
      config.custom[CUSTOM[feature]?.group ?? ""] === true &&
      (breakpoint === BASE || isResponsive(config, feature)),
  );
  const held = FEATURES.filter((feature) => {
    const parsed = parseValue(values[feature]?.[breakpoint] ?? "");
    return parsed !== null && parsed.kind !== "token";
  });
  const [feature, setFeature] = useState<Feature | "">("");
  const [draft, setDraft] = useState("");
  if (editable.length === 0 && held.length === 0) return null;

  const chosen = editable.find((candidate) => candidate === feature) ?? editable[0];
  const problem = chosen && draft !== "" ? customProblem(config, chosen, draft) : null;
  const add = () => {
    const parsed = parseValue(draft);
    if (!chosen || !parsed || problem) return;
    onChange({ style: withValue(values, chosen, breakpoint, formatValue(parsed)) });
    setDraft("");
  };
  return (
    <section aria-labelledby={`${id}-title`} className="rubrel-style-panel">
      <h3 id={`${id}-title`} className="font-semibold">
        {t("editor.styles.custom")}
      </h3>
      {held.length > 0 && (
        <ul className="flex flex-col gap-1">
          {held.map((held) => (
            <li key={held} className="flex items-center justify-between gap-2">
              <span>
                {featureName(held)}: <code>{values[held]?.[breakpoint]}</code>
              </span>
              <button
                type="button"
                className="rubrel-button-secondary"
                onClick={() => onChange({ style: withValue(values, held, breakpoint, null) })}
              >
                {t("editor.styles.reset", { control: featureName(held) })}
              </button>
            </li>
          ))}
        </ul>
      )}
      {editable.length > 0 &&
        (canManage ? (
          <form
            className="flex flex-col gap-2"
            onSubmit={(event) => {
              event.preventDefault();
              add();
            }}
          >
            <label htmlFor={`${id}-feature`}>{t("editor.styles.custom.feature")}</label>
            <select
              id={`${id}-feature`}
              className="rubrel-input"
              value={chosen}
              onChange={(event) => setFeature(event.target.value as Feature)}
            >
              {editable.map((candidate) => (
                <option key={candidate} value={candidate}>
                  {featureName(candidate)}
                </option>
              ))}
            </select>
            <label htmlFor={`${id}-value`}>{t("editor.styles.custom.value")}</label>
            <input
              id={`${id}-value`}
              className="rubrel-input"
              value={draft}
              spellCheck={false}
              autoComplete="off"
              aria-invalid={problem ? true : undefined}
              aria-describedby={`${id}-help`}
              onChange={(event) => setDraft(event.target.value.trim())}
            />
            <p id={`${id}-help`} className={problem ? "rubrel-warning" : "text-sm text-muted-foreground"}>
              {problem
                ? t(PROBLEMS[problem], { max: String(config.custom.maxLength ?? "") })
                : t("editor.styles.custom.hint")}
            </p>
            <button
              type="submit"
              className="rubrel-button-secondary self-start"
              disabled={draft === "" || problem !== null}
            >
              {t("editor.styles.custom.add")}
            </button>
          </form>
        ) : (
          <p className="text-sm text-muted-foreground">{t("editor.styles.custom.denied")}</p>
        ))}
    </section>
  );
}
