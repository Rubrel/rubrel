import type { EmbedInfo } from "../../editor/types";
import { ApiError, request } from "../api";

// The media library's calls (ADR 0049).

export type Ratio = "square" | "wide" | "portrait";

export type Rect = { x: number; y: number; width: number; height: number };

export type Asset = {
  id: string;
  filename: string;
  library?: string;
  // The values of the library's metadata fields.
  data?: Record<string, unknown>;
  mime_type: string;
  size: number;
  width?: number;
  height?: number;
  alt?: string;
  credit?: string;
  license?: string;
  expires_on?: string;
  rights?: "expiring" | "expired";
  focal_point?: { x: number; y: number };
  crops?: Partial<Record<Ratio, Rect>>;
  thumbnail_url?: string;
  preview_url?: string;
  url?: string;
  // Other files with exactly the same bytes (at most 10).
  duplicates?: string[];
};

export type Usage = {
  collection: string;
  entry_id: string;
  slug: string;
  title?: string;
  published: boolean;
};

export type AssetQuery = {
  q?: string;
  library?: string;
  kind?: "image" | "file" | "video" | "audio" | "captions" | "";
  expiring?: boolean;
  duplicates?: boolean;
  after?: string;
};

export type AssetPage = { assets: Asset[]; page: { next?: string } };

const assetPath = (id: string) => `/assets/${encodeURIComponent(id)}`;

export function listAssets({
  q,
  library,
  kind,
  expiring,
  duplicates,
  after,
}: AssetQuery): Promise<AssetPage> {
  const query = new URLSearchParams({
    ...(q ? { q } : {}),
    ...(library ? { library } : {}),
    ...(kind ? { kind } : {}),
    ...(expiring ? { expiring: "true" } : {}),
    ...(duplicates ? { duplicates: "true" } : {}),
    ...(after ? { "page[after]": after } : {}),
  });
  return request<AssetPage>("GET", `/assets?${query}`);
}

export const getAsset = (id: string) => request<Asset>("GET", assetPath(id));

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

export const usagesOf = (id: string) =>
  request<{ usages: Usage[]; hidden: number }>("GET", `${assetPath(id)}/usages`);

export const deleteAsset = (id: string, force: boolean) =>
  request<undefined>("DELETE", `${assetPath(id)}${force ? "?force=true" : ""}`);

// A search or a filter the person chose: the kind an image block imposes is not one.
export const isNarrowed = ({ q, kind, library, expiring, duplicates }: AssetQuery, fixed?: string) =>
  !!(q || (!fixed && kind) || library || expiring || duplicates);

// What the server knows of the address of a video; null when no provider has it.
export const describeEmbed = (url: string): Promise<EmbedInfo | null> =>
  request<EmbedInfo>("GET", `/embeds/video?url=${encodeURIComponent(url)}`).catch((error: unknown) => {
    if (error instanceof ApiError && error.status === 422) return null;
    throw error;
  });
