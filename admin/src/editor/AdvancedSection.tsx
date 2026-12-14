import type { Editor } from "@tiptap/core";
import { useId, useState } from "react";
import { t } from "../i18n";
import type { SelectedBlock } from "./inspector-fields";
import { updateAttributes } from "./inspector-update";
import { anchorProblem, anchorTaken, MAX_CLASSES, parseClasses } from "./advanced-rules";
import { supportsOf } from "./styles/supports";
import { styleSchema } from "./native-blocks";
import type { BlockRegistry } from "./registry";

// The Advanced section of the Settings tab (ADR 0042, docs/specs/Block-styles.md section 8): the
// block's HTML anchor and its additional CSS classes, collapsed, each with its rule as help text.
// A value is written only when it is valid, so the stored attribute always passes the rule the
// published page checks again (Go drops a bad one).

function Field(props: {
  label: string;
  help: string;
  stored: string;
  problem: (value: string) => string | null;
  write: (value: string) => void;
}) {
  const id = useId();
  const [draft, setDraft] = useState(props.stored);
  const problem = props.problem(draft);
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="font-medium">
        {props.label}
      </label>
      <input
        id={id}
        className="rubrel-input"
        value={draft}
        aria-invalid={problem ? true : undefined}
        aria-describedby={`${id}-help`}
        onChange={(event) => {
          setDraft(event.target.value);
          if (!props.problem(event.target.value)) props.write(event.target.value);
        }}
      />
      <p id={`${id}-help`} className={problem ? "rubrel-warning" : "text-sm text-muted-foreground"}>
        {problem ?? props.help}
      </p>
    </div>
  );
}

export function AdvancedSection(props: { editor: Editor; registry: BlockRegistry; selected: SelectedBlock }) {
  const { editor, selected } = props;
  const schema = styleSchema(props.registry, selected.type);
  const supports = schema ? supportsOf(schema) : null;
  if (!supports || (!supports.has("anchor") && !supports.has("className"))) return null;
  const write = (key: string) => (value: string) =>
    updateAttributes(editor, selected, { [key]: value === "" ? null : value });
  const stored = (key: string) => (typeof selected.attrs[key] === "string" ? selected.attrs[key] : "");
  return (
    <details className="rubrel-section">
      <summary>{t("editor.advanced.title")}</summary>
      <div className="flex flex-col gap-4">
        {supports.has("anchor") && (
          <Field
            key={`anchor-${selected.pos}`}
            label={t("editor.advanced.anchor")}
            help={t("editor.advanced.anchor.help")}
            stored={stored("anchor")}
            problem={(value) =>
              anchorProblem(value, value !== "" && anchorTaken(editor.state.doc, value, selected.pos))
            }
            write={write("anchor")}
          />
        )}
        {supports.has("className") && (
          <Field
            key={`classes-${selected.pos}`}
            label={t("editor.advanced.classes")}
            help={t("editor.advanced.classes.help", { max: String(MAX_CLASSES) })}
            stored={stored("className")}
            problem={(value) => parseClasses(value).problem}
            write={(value) => write("className")(parseClasses(value).classes)}
          />
        )}
      </div>
    </details>
  );
}
