import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { createRoot } from "react-dom/client";
import { ACCEPT } from "../../editor/media-accept";
import { format } from "../../i18n";
import type { MediaFile, MediaKind } from "../../editor/types";
import { getAsset, type Asset } from "./api";
import { MediaBrowser } from "./MediaBrowser";
import { mm } from "./media-messages";
import { upload as send } from "./upload";

// The library as the editor's blocks use it.

// The dialog's words, by what it is opened for.
const TITLES: Record<MediaKind, string> = {
  image: "Choose an image",
  file: "Choose a file",
  video: "Choose a video",
  audio: "Choose a recording",
  captions: "Choose captions",
};

const fileOf = (asset: Asset): MediaFile => ({
  id: asset.id,
  name: asset.filename,
  alt: asset.alt,
  preview: asset.preview_url,
  url: asset.url,
});

export const get = async (id: string) => fileOf(await getAsset(id));

export const upload = async (file: File) => get(await send(file));

export { describeEmbed as describe } from "./api";

// The library in a modal dialog over the editor: the focus stays in it, Escape closes it, and the focus
// goes back where it was.
export function pick(kind?: MediaKind): Promise<MediaFile | null> {
  return new Promise((resolve) => {
    const host = document.body.appendChild(document.createElement("div"));
    const root = createRoot(host);
    const title = format(TITLES[kind ?? "file"]);
    const before = document.activeElement;
    let chosen: MediaFile | null = null;
    const close = () => {
      root.unmount();
      host.remove();
      if (before instanceof HTMLElement) before.focus();
      resolve(chosen);
    };
    const select = (asset: Asset) => {
      chosen = fileOf(asset);
      close();
    };
    root.render(
      <Dialog open onOpenChange={(open) => !open && close()}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-4xl" aria-label={title}>
          <div className="flex items-center justify-between gap-3">
            <DialogTitle>{title}</DialogTitle>
            <Button variant="outline" onClick={close}>
              {mm("media.cancel")}
            </Button>
          </div>
          <MediaBrowser kind={kind} accept={kind && ACCEPT[kind]} onSelect={select} onUploaded={select} />
        </DialogContent>
      </Dialog>,
    );
  });
}
