import { request } from "../api";
import { assetPath, type Asset, type Ratio, type Rect } from "./api";

// What can be done to one file, fetched with its details (AssetDetail.tsx).

export const describeAsset = (
  id: string,
  details: { alt: string; credit: string; license: string; expires_on: string },
) => request<Asset>("PATCH", assetPath(id), details);

export const setFocalPoint = (id: string, point: { x: number; y: number }) =>
  request<Asset>("PUT", `${assetPath(id)}/focal-point`, point);

export const setCrop = (id: string, ratio: Ratio, rect: Rect) =>
  request<Asset>("PUT", `${assetPath(id)}/crops/${ratio}`, rect);

export const removeCrop = (id: string, ratio: Ratio) =>
  request<Asset>("DELETE", `${assetPath(id)}/crops/${ratio}`);
