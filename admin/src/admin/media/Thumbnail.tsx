import type { Asset } from "./api";

export function Thumbnail({ asset }: { asset: Asset }) {
  return asset.thumbnail_url ? (
    // The file name beside it says what it is.
    <img src={asset.thumbnail_url} alt="" loading="lazy" className="media-thumbnail" />
  ) : (
    <span className="media-thumbnail media-type" aria-hidden="true">
      {asset.mime_type.split("/")[1]}
    </span>
  );
}
