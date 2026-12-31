import type { Editor } from "@tiptap/core";
import { useEffect, useEffectEvent, useState } from "react";
import { Button } from "@/components/ui/button";
import type { SelectedBlock } from "./inspector-fields";
import { updateAttributes } from "./inspector-update";
import { mediaHost } from "./media-host";
import type { EmbedInfo } from "./types";
import { words } from "./words";

// Under the address of an embed (F-EDIT-01, ADR 0102): what visitors will get of it, and the video's own title
// to take. The host asks its server; the editor never speaks to the provider.

const w = words({
  player: "{provider}. Visitors start the video on the page.",
  off: "{provider} is turned off on this site. Visitors get a link.",
  unknown: "This is not the address of a video that can be played here. Visitors get a link.",
  title: "Use the title “{title}”",
});

// Typing an address asks once, not at each letter.
const PAUSE = 500;

export function EmbedCheck({ editor, selected }: { editor: Editor; selected: SelectedBlock }) {
  const describe = mediaHost(editor)?.embed;
  const url = String(selected.attrs.url ?? "").trim();
  // null is an address no provider has.
  const [found, setFound] = useState<{ url: string; info: EmbedInfo | null }>();
  const ask = useEffectEvent(async () => describe?.(url));
  useEffect(() => {
    if (!url) return;
    let current = true;
    const timer = setTimeout(() => {
      // Without an answer there is nothing to say: the block works all the same.
      ask().then(
        (info) => current && info !== undefined && setFound({ url, info }),
        () => undefined,
      );
    }, PAUSE);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [url]);
  const info = found?.url === url ? found.info : undefined;
  const offered = info?.title && info.title !== selected.attrs.title ? info.title : "";
  return (
    <>
      <p role="status" className="rubrel-hint">
        {info === null && w("unknown")}
        {info && w(info.enabled ? "player" : "off", { provider: info.provider })}
      </p>
      {offered && (
        <Button
          variant="outline"
          type="button"
          className="h-auto justify-between py-2 text-left whitespace-normal"
          onClick={() => updateAttributes(editor, selected, { title: offered })}
        >
          {w("title", { title: offered })}
        </Button>
      )}
    </>
  );
}
