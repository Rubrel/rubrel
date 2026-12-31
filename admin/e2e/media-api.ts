import type { Route } from "@playwright/test";

// The media routes of the fake server: assets and the resumable upload that makes one.

export type FakeAsset = {
  id: string;
  library?: string;
  data?: Record<string, unknown>;
  filename: string;
  mime_type: string;
  size: number;
  width?: number;
  height?: number;
  alt?: string;
  credit?: string;
  license?: string;
  expires_on?: string;
  rights?: string;
  focal_point?: { x: number; y: number };
  crops?: Record<string, unknown>;
  thumbnail_url?: string;
  preview_url?: string;
  url: string;
  // Other files with the same bytes: the fake server says so of a file whose name holds "copy".
  duplicates?: string[];
  // Entries that use it, and whether deleting must be forced.
  usages?: { collection: string; entry_id: string; slug: string; title: string; published: boolean }[];
};

// A grey pixel.
export const PIXEL = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNs+M/wHwAF/gJ/lXlWBwAAAABJRU5ErkJggg==",
  "base64",
);

export const photoOf = (id: string, filename: string): FakeAsset => ({
  id,
  filename,
  mime_type: "image/png",
  size: 2048,
  width: 1600,
  height: 900,
  focal_point: { x: 0.5, y: 0.5 },
  thumbnail_url: `/media/${id}/320/${filename}`,
  preview_url: `/media/${id}/1280/${filename}`,
  url: `/media/${id}/1280/${filename}`,
});

// As the server answers: only an image has renditions to preview, another file has its name.
const TYPES: Record<string, string> = {
  pdf: "application/pdf",
  mp4: "video/mp4",
  mp3: "audio/mpeg",
  vtt: "text/vtt",
};

export function uploaded(id: string, filename: string): FakeAsset {
  const type = TYPES[filename.split(".").pop() ?? ""];
  return type
    ? { id, filename, mime_type: type, size: 2048, url: `/media/${id}/${filename}` }
    : photoOf(id, filename);
}

const isOf = (kind: string | null, { mime_type: type }: FakeAsset) =>
  !kind ||
  (kind === "file"
    ? !type.startsWith("image/")
    : kind === "captions"
      ? type === "text/vtt"
      : type.startsWith(`${kind}/`));

const json = (route: Route, body: unknown, status = 200) => route.fulfill({ status, json: body });

function upload(assets: FakeAsset[], route: Route) {
  const request = route.request();
  if (request.method() === "POST") {
    const encoded = /filename ([^,]+)/.exec(request.headers()["upload-metadata"] ?? "")?.[1] ?? "";
    const name = Buffer.from(encoded, "base64").toString();
    const into = /,library ([^,]+)/.exec(request.headers()["upload-metadata"] ?? "")?.[1] ?? "";
    const library = Buffer.from(into, "base64").toString();
    return route.fulfill({
      status: 201,
      headers: { Location: `/api/v1/uploads/${encodeURIComponent(name)}~${library}` },
    });
  }
  const [encodedName = "", library] = (new URL(request.url()).pathname.split("/").pop() ?? "").split("~");
  const name = decodeURIComponent(encodedName);
  if (name.endsWith(".svg")) {
    return route.fulfill({ status: 415, body: "ERR_UNSUPPORTED_TYPE: this file type is not accepted\n" });
  }
  const asset = uploaded(`a${assets.length + 1}`, name);
  if (name.includes("copy")) asset.duplicates = ["a1"];
  if (library) asset.library = library;
  assets.unshift(asset);
  return route.fulfill({
    status: 204,
    headers: { "Upload-Offset": String(request.postDataBuffer()?.length ?? 0), "Rubrel-Asset-Id": asset.id },
  });
}

function change(assets: FakeAsset[], route: Route, asset: FakeAsset, [action, name]: string[]) {
  const request = route.request();
  const method = request.method();
  if (action === "usages") return json(route, { usages: asset.usages ?? [], hidden: 0 });
  // Images of the same size stand for lookalikes.
  if (action === "similar") {
    return json(route, { assets: assets.filter((a) => a !== asset && a.size === asset.size) });
  }
  if (action === "focal-point") asset.focal_point = request.postDataJSON();
  else if (action === "crops") {
    const others = Object.entries(asset.crops ?? {}).filter(([ratio]) => ratio !== name);
    const drawn = method === "PUT" ? [[name, request.postDataJSON()]] : [];
    asset.crops = Object.fromEntries([...others, ...drawn]);
  } else if (method === "PATCH") Object.assign(asset, request.postDataJSON());
  else if (method === "DELETE") {
    if (asset.usages?.length && !new URL(request.url()).searchParams.has("force")) {
      return json(route, { detail: "The file is used." }, 409);
    }
    assets.splice(assets.indexOf(asset), 1);
    return route.fulfill({ status: 204 });
  }
  return json(route, asset);
}

function list(assets: FakeAsset[], route: Route) {
  const query = new URL(route.request().url()).searchParams;
  const library = query.get("library");
  const found = assets.filter(
    (asset) =>
      isOf(query.get("kind"), asset) &&
      asset.filename.includes(query.get("q") ?? "") &&
      (!library || (asset.library ?? "default") === library) &&
      (query.get("expiring") !== "true" || asset.rights) &&
      (query.get("duplicates") !== "true" || asset.duplicates?.length),
  );
  return json(route, { assets: found, page: {} });
}

export function media(assets: FakeAsset[], route: Route, [root]: (string | undefined)[]) {
  if (root === "uploads") return upload(assets, route);
  const [, , , , id, ...rest] = new URL(route.request().url()).pathname.split("/");
  if (!id) return list(assets, route);
  const asset = assets.find((a) => a.id === id);
  return asset ? change(assets, route, asset, rest) : json(route, { detail: "Not found" }, 404);
}

type Library = { handle: string; name: string; fields: Record<string, unknown>[] };

export type Shelves = {
  libraries: Library[];
  searches: { id: string; name: string; filter: Record<string, unknown> }[];
};

export const newShelves = (): Shelves => ({
  libraries: [
    { handle: "default", name: "Main library", fields: [] },
    { handle: "press", name: "Press", fields: [{ key: "agency", type: "text", label: "Agency" }] },
  ],
  searches: [],
});

// The libraries and smart collections.
export function shelves(all: Shelves, route: Route, id?: string) {
  const request = route.request();
  const method = request.method();
  const libraries = new URL(request.url()).pathname.includes("/asset-libraries");
  if (method === "GET") {
    const body = libraries ? { libraries: all.libraries, can_manage: true } : { searches: all.searches };
    return json(route, body);
  }
  if (method === "DELETE") {
    all.libraries = all.libraries.filter((l) => l.handle !== id);
    all.searches = all.searches.filter((s) => s.id !== id);
    return route.fulfill({ status: 204 });
  }
  const body = request.postDataJSON();
  if (!libraries) {
    const search = { id: `s${all.searches.length + 1}`, ...body };
    all.searches.push(search);
    return json(route, search, 201);
  }
  const library = { handle: id, ...body } as Library;
  all.libraries = [...all.libraries.filter((l) => l.handle !== library.handle), library];
  return json(route, library, method === "POST" ? 201 : 200);
}
