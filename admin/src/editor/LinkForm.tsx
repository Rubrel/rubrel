import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { t } from "../i18n";
import { linkFromInput } from "./link";
import { linkRel } from "./safe-url";

const actionClass = "rounded-sm px-2 py-1 text-sm hover:bg-accent";
const boxClass = "rounded-sm border border-border bg-popover p-2 text-popover-foreground shadow-overlay";

// The link dialog, of the text of the document and of the rich props typed in place. Only safe URLs are
// accepted (safeUrl, after linkFromInput turns "example.com" into https). Escape closes it.
export function LinkForm(props: {
  current: string | null;
  apply: (href: string) => void;
  remove: () => void;
  cancel: () => void;
}) {
  const { current, remove } = props;
  const [value, setValue] = useState(current ?? "");
  const [invalid, setInvalid] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const id = useId();

  useEffect(() => {
    input.current?.focus();
    input.current?.select();
  }, []);

  const apply = (event: FormEvent) => {
    event.preventDefault();
    const href = linkFromInput(value);
    if (!href) {
      setInvalid(true);
      input.current?.focus();
      return;
    }
    props.apply(href);
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      props.cancel();
    }
  };

  return (
    <div
      role="dialog"
      aria-label={t("editor.link.label")}
      className={`${boxClass} w-80`}
      onKeyDown={onKeyDown}
    >
      <form onSubmit={apply} className="flex flex-col gap-2">
        <Label htmlFor={`${id}-url`} className="text-sm font-medium">
          {t("editor.link.url")}
        </Label>
        <Input
          ref={input}
          id={`${id}-url`}
          type="text"
          inputMode="url"
          autoComplete="off"
          placeholder={t("editor.link.placeholder")}
          value={value}
          aria-invalid={invalid || undefined}
          aria-describedby={invalid ? `${id}-error` : undefined}
          onChange={(event) => {
            setValue(event.target.value);
            setInvalid(false);
          }}
          className="w-full rounded-sm border border-input bg-background px-2 py-1.5"
        />
        {invalid && (
          <p id={`${id}-error`} className="text-sm text-destructive">
            {t("editor.link.invalid")}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-1">
          <button
            type="submit"
            className={`${actionClass} bg-primary text-primary-foreground hover:bg-primary`}
          >
            {t("editor.link.apply")}
          </button>
          {current && (
            <a href={current} target="_blank" rel={linkRel(current) ?? undefined} className={actionClass}>
              {t("editor.link.open")}
            </a>
          )}
          {current && (
            <button type="button" className={actionClass} onClick={remove}>
              {t("editor.link.remove")}
            </button>
          )}
          <button type="button" className={actionClass} onClick={props.cancel}>
            {t("editor.link.cancel")}
          </button>
        </div>
      </form>
    </div>
  );
}
