import type { Editor } from "@tiptap/core";
import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { t } from "../i18n";
import { blockLink, inText } from "./formatting";
import type { BlockRegistry } from "./registry";
import { linkFromInput, linkRel } from "./link";
import { safeUrl } from "./safe-url";

const setBlockLink = (
  chain: ReturnType<typeof inText>,
  target: NonNullable<ReturnType<typeof blockLink>>,
  href: string,
) => chain.command(({ tr }) => !!tr.setNodeAttribute(target.pos, target.key, href));

const actionClass = "rounded-sm px-2 py-1 text-sm hover:bg-accent";

// Adds, edits, opens or removes the link of the selection. Only safe URLs are accepted (safeUrl,
// after linkFromInput turns "example.com" into https). Escape or a click back in the text closes
// it; focus returns to the text with the selection kept. In a block that is a link (a button), it
// edits the block's link prop.
export function LinkPopover(props: { editor: Editor; registry: BlockRegistry; close: () => void }) {
  const { editor, close } = props;
  const target = blockLink(editor.state, props.registry);
  const current = safeUrl(target ? target.href : editor.getAttributes("link").href);
  const [value, setValue] = useState(current ?? "");
  const [invalid, setInvalid] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const id = useId();

  useEffect(() => {
    input.current?.focus();
    input.current?.select();
  }, []);
  useEffect(() => {
    const dom = editor.view.dom;
    dom.addEventListener("pointerdown", close);
    return () => dom.removeEventListener("pointerdown", close);
  }, [editor, close]);

  const done = () => {
    close();
    editor.view.focus();
  };
  const apply = (event: FormEvent) => {
    event.preventDefault();
    const href = linkFromInput(value);
    if (!href) {
      setInvalid(true);
      input.current?.focus();
      return;
    }
    const chain = inText(editor);
    if (target) {
      setBlockLink(chain, target, href);
    } else if (editor.state.selection.empty && !current) {
      // No text selected: the address itself becomes the linked text, as in Gutenberg.
      chain.insertContent({ type: "text", text: href, marks: [{ type: "link", attrs: { href } }] });
    } else {
      // A caret inside a link edits that whole link; a selection is linked exactly as selected.
      if (editor.state.selection.empty) chain.extendMarkRange("link");
      chain.setLink({ href });
    }
    chain.run();
    close();
  };
  const remove = () => {
    const chain = inText(editor);
    if (target) setBlockLink(chain, target, "");
    else chain.extendMarkRange("link").unsetLink();
    chain.run();
    close();
  };
  const onKeyDown = (event: KeyboardEvent) => {
    if (event.key === "Escape") {
      event.preventDefault();
      done();
    }
  };

  return (
    <div
      role="dialog"
      aria-label={t("editor.link.label")}
      className="w-80 rounded-sm border border-border bg-popover p-2 text-popover-foreground shadow-sm"
      onKeyDown={onKeyDown}
    >
      <form onSubmit={apply} className="flex flex-col gap-2">
        <label htmlFor={`${id}-url`} className="text-sm font-medium">
          {t("editor.link.url")}
        </label>
        <input
          ref={input}
          id={`${id}-url`}
          type="text"
          inputMode="url"
          autoComplete="off"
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
          <button type="button" className={actionClass} onClick={done}>
            {t("editor.link.cancel")}
          </button>
        </div>
      </form>
    </div>
  );
}
