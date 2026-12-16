import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import type { Editor } from "@tiptap/core";
import { useEffect, useMemo, useState } from "react";
import { documentMarkdown } from "./block-clipboard";
import { MARKDOWN } from "./markdown-module";
import type { BlockRegistry } from "./registry";
import type { View } from "./ModeItems";
import { words } from "./words";

// The Markdown and JSON views of the entry (K9, G5): its text, read-only, as it is stored or
// exported. Editing the page stays in the visual editor: raw text would have to be parsed and
// checked against the schemas again. A lazy chunk, fetched when a view is chosen.
const w = words({
  markdown: "Markdown of the entry",
  json: "JSON of the entry",
  back: "Back to the visual editor",
  note: "Read-only. Go back to the visual editor to change the entry.",
});

export default function SourceView(props: {
  editor: Editor;
  registry: BlockRegistry;
  view: Exclude<View, "visual">;
  onBack: () => void;
}) {
  const { editor, registry, view } = props;
  const [loaded, setLoaded] = useState(MARKDOWN.get() !== undefined);
  useEffect(() => {
    if (!loaded) void MARKDOWN.load().then(() => setLoaded(true));
  }, [loaded]);
  const text = useMemo(
    () =>
      view === "json"
        ? JSON.stringify(editor.getJSON(), null, 2)
        : loaded
          ? documentMarkdown(editor, registry)
          : "",
    [editor, registry, view, loaded],
  );
  return (
    <div className="rubrel-source">
      <p className="text-sm text-muted-foreground">{w("note")}</p>
      <Textarea readOnly aria-label={w(view)} className="rubrel-source-text" value={text} />
      <Button variant="outline" type="button" onClick={props.onBack}>
        {w("back")}
      </Button>
    </div>
  );
}
