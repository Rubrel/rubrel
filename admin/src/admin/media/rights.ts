import type { Asset } from "./api";
import { mm } from "./messages";

export const rightsLabel = (asset: Asset) =>
  asset.rights && mm(asset.rights === "expired" ? "media.expired" : "media.expiringSoon");
