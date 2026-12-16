import type { Asset } from "./api";
import { mm } from "./media-messages";

export const isDuplicate = (asset: Asset) => (asset.duplicates?.length ?? 0) > 0;

export const rightsLabel = (asset: Asset) =>
  asset.rights && mm(asset.rights === "expired" ? "media.expired" : "media.expiringSoon");
