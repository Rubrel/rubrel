import { request } from "../api";
import type { Field } from "../model";
import type { Asset, AssetQuery } from "./api";

// Libraries, smart collections and near-duplicates (F-MED-02, F-MED-05, ADR 0090).

export type Library = { handle: string; name: string; fields: Field[] };

export type Libraries = { libraries: Library[]; can_manage: boolean };

export type Filter = Pick<AssetQuery, "q" | "kind" | "library" | "expiring" | "duplicates">;

export type Search = { id: string; name: string; filter: Filter };

const libraryPath = (handle: string) => `/asset-libraries/${encodeURIComponent(handle)}`;

export const listLibraries = () => request<Libraries>("GET", "/asset-libraries");

export const createLibrary = (library: Library) => request<Library>("POST", "/asset-libraries", library);

export const updateLibrary = ({ handle, name, fields }: Library) =>
  request<Library>("PUT", libraryPath(handle), { name, fields });

export const deleteLibrary = (handle: string) => request<undefined>("DELETE", libraryPath(handle));

export const listSearches = () => request<{ searches: Search[] }>("GET", "/asset-searches");

export const createSearch = (name: string, filter: Filter) =>
  request<Search>("POST", "/asset-searches", { name, filter });

export const deleteSearch = (id: string) =>
  request<undefined>("DELETE", `/asset-searches/${encodeURIComponent(id)}`);

export const fileAsset = (id: string, change: { library?: string; data?: Record<string, unknown> }) =>
  request<Asset>("PATCH", `/assets/${encodeURIComponent(id)}`, change);

export const similarAssets = (id: string) =>
  request<{ assets: Asset[] }>("GET", `/assets/${encodeURIComponent(id)}/similar`);
