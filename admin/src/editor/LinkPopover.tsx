import type { Editor } from "@tiptap/core";
import { useEffect } from "react";
import { t } from "../i18n";
import { blockLink, inText, removeLink, setBlockLink } from "./formatting";
import type { BlockRegistry } from "./registry";
import { LinkForm } from "./LinkForm";
import { linkRel, safeUrl } from "./safe-url";

const actionClass = "rounded-sm px-2 py-1 text-sm hover:bg-accent";
const boxClass = "rounded-sm border border-border bg-popover p-2 text-popover-foreground shadow-overlay";

// What a click in a link shows, as in Gutenberg: the address, which opens in a new tab, then edit
// and remove. It keeps the caret in the text; Mod-k reaches the same actions from the keyboard.
export function LinkPreview(props: {
  editor: Editor;
  registry: BlockRegistry;
  href: string;
  edit: () => void;
}) {
  const href = safeUrl(props.href);
  if (!href) return null;
  return (
    <div
      role="group"
      aria-label={t("editor.link.label")}
      className={`${boxClass} flex max-w-80 items-center gap-1`}
      onMouseDown={(event) => event.preventDefault()}
    >
      <a href={href} target="_blank" rel={linkRel(href) ?? undefined} className={`${actionClass} truncate`}>
        {href}
      </a>
      <button type="button" className={`${actionClass} shrink-0`} onClick={props.edit}>
        {t("editor.link.edit")}
      </button>
      <button
        type="button"
        className={`${actionClass} shrink-0`}
        onClick={() => removeLink(props.editor, props.registry)}
      >
        {t("editor.link.remove")}
      </button>
    </div>
  );
}

// Adds, edits, opens or removes the link of the selection (LinkForm.tsx). A click back in the text
// closes it; focus returns to the text with the selection kept. In a block that is a link (a button), it
// edits the block's link prop.
export function LinkPopover(props: { editor: Editor; registry: BlockRegistry; close: () => void }) {
  const { editor, close } = props;
  const target = blockLink(editor.state, props.registry);
  const current = safeUrl(target ? target.href : editor.getAttributes("link").href);

  useEffect(() => {
    const dom = editor.view.dom;
    dom.addEventListener("pointerdown", close);
    return () => dom.removeEventListener("pointerdown", close);
  }, [editor, close]);

  const done = () => {
    close();
    editor.view.focus();
  };
  const apply = (href: string) => {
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
    removeLink(editor, props.registry);
    close();
  };

  return <LinkForm current={current} apply={apply} remove={remove} cancel={done} />;
}
