import type { Editor } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";
import { useMemo } from "react";
import { t } from "../i18n";
import { documentCounts, headingOutline, headingPos } from "./document-stats";
import { countBlocks } from "./document-tree";
import type { BlockRegistry } from "./registry";

// Spec: ADR-0037. The outline tab of the document overview: the headings and the document's figures.
export default function Outline({
  editor,
  registry,
  textVersion,
}: {
  editor: Editor;
  registry: BlockRegistry;
  textVersion: number;
}) {
  const { headings, counts, blocks } = useMemo(
    () => {
      const doc = editor.state.doc;
      return {
        headings: headingOutline(doc),
        counts: documentCounts(doc),
        blocks: countBlocks(doc, registry),
      };
    },
    // textVersion: recomputed when the document changed (throttled while typing).
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [editor, registry, textVersion],
  );
  const select = (index: number) => {
    const pos = headingPos(editor.state.doc, index);
    const node = pos === null ? null : editor.state.doc.nodeAt(pos);
    if (pos === null || !node) return;
    const end = TextSelection.create(editor.state.doc, pos + node.nodeSize - 1);
    editor.view.dispatch(editor.state.tr.setSelection(end).scrollIntoView());
    editor.commands.focus();
  };
  const figures: [string, string | number][] = [
    [t("editor.stats.words"), counts.words],
    [t("editor.stats.characters"), counts.characters],
    [t("editor.stats.blocks"), blocks],
    [
      t("editor.stats.readingTime"),
      counts.readingMinutes < 1
        ? t("editor.stats.underAMinute")
        : t("editor.stats.minutes", { count: counts.readingMinutes }),
    ],
  ];
  return (
    <div className="flex flex-col gap-3">
      <details open className="rubrel-section">
        <summary>{t("editor.stats.title")}</summary>
        <dl aria-label={t("editor.stats.label")} className="grid grid-cols-2 gap-x-3 gap-y-1 text-sm">
          {figures.map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-muted-foreground">{label}</dt>
              <dd className="text-end tabular-nums">{value}</dd>
            </div>
          ))}
        </dl>
      </details>
      <details open className="rubrel-section">
        <summary>{t("editor.outline.headings")}</summary>
        {headings.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t("editor.outline.empty")}</p>
        ) : (
          <ol className="flex flex-col text-sm">
            {headings.map((heading, index) => (
              <li key={index} style={{ paddingInlineStart: `${(heading.level - 1) * 0.75}rem` }}>
                <button
                  type="button"
                  className="flex w-full items-baseline gap-2 rounded-sm px-1 py-0.5 text-start hover:bg-accent"
                  onClick={() => select(index)}
                >
                  <span className="text-muted-foreground">
                    {t("editor.outline.level", { level: heading.level })}
                  </span>
                  <span className="min-w-0 flex-1 truncate">
                    {heading.text || t("editor.outline.emptyHeading")}
                  </span>
                </button>
                {heading.skipped && (
                  <p className="px-1 text-sm text-warning">{t("editor.outline.skipped")}</p>
                )}
              </li>
            ))}
          </ol>
        )}
      </details>
    </div>
  );
}
