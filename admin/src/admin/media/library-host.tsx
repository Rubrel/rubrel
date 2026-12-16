import { createRoot } from "react-dom/client";
import type { MediaFile, MediaKind } from "../../editor/types";
import { getAsset, type Asset } from "./api";
import { MediaBrowser } from "./MediaBrowser";
import { mm } from "./messages";
import { upload as send } from "./upload";

// The library as the editor's blocks use it.

const fileOf = (asset: Asset): MediaFile => ({
  id: asset.id,
  name: asset.filename,
  alt: asset.alt,
  preview: asset.preview_url,
});

export const get = async (id: string) => fileOf(await getAsset(id));

export const upload = async (file: File) => get(await send(file));

// The library in a modal dialog over the editor: the browser keeps the focus in it, Escape closes it,
// and the focus goes back where it was.
export function pick(kind?: MediaKind): Promise<MediaFile | null> {
  return new Promise((resolve) => {
    const dialog = document.createElement("dialog");
    dialog.className = "admin-dialog media-picker";
    const title = mm(`media.pick.${kind ?? "file"}`);
    dialog.setAttribute("aria-label", title);
    const before = document.activeElement;
    document.body.append(dialog);
    const root = createRoot(dialog);
    let chosen: MediaFile | null = null;
    const select = (asset: Asset) => {
      chosen = fileOf(asset);
      dialog.close();
    };
    dialog.addEventListener("close", () => {
      root.unmount();
      dialog.remove();
      if (before instanceof HTMLElement) before.focus();
      resolve(chosen);
    });
    root.render(
      <>
        <div className="media-picker-head">
          <h2>{title}</h2>
          <button type="button" className="admin-button" onClick={() => dialog.close()}>
            {mm("media.cancel")}
          </button>
        </div>
        <MediaBrowser kind={kind} onSelect={select} onUploaded={select} />
      </>,
    );
    dialog.showModal();
  });
}
