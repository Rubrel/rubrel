import { API, ApiError, csrfHeaders, sessionEnded } from "../api";

// A resumable upload (tus 1.0, F-MED-01): the file goes in chunks; a chunk that fails is sent again
// from what the server holds, and choosing the same file again resumes it. Written here: the usual
// client brings dependencies the license gate refuses (ADR 0049).

export const CHUNK_SIZE = 5 * 1024 * 1024;
const RETRY_DELAYS = [1000, 3000, 5000];
const ENDPOINT = `${API}/uploads/`;
const ASSET_HEADER = "Rubrel-Asset-Id";

const base64 = (text: string) =>
  btoa(Array.from(new TextEncoder().encode(text), (b) => String.fromCharCode(b)).join(""));

// Where an unfinished upload of this very file was left, for the life of the tab.
const memoryKey = (file: File) => `rubrel.upload.${file.name}.${file.size}.${file.lastModified}`;

const recall = (key: string) => {
  try {
    return sessionStorage.getItem(key);
  } catch {
    return null;
  }
};

const remember = (key: string, url: string | null) => {
  try {
    if (url === null) sessionStorage.removeItem(key);
    else sessionStorage.setItem(key, url);
  } catch {
    // Not remembered: the upload starts again next time.
  }
};

async function send(url: string, init: RequestInit & { headers?: Record<string, string> }) {
  return fetch(url, {
    ...init,
    credentials: "same-origin",
    headers: { "Tus-Resumable": "1.0.0", ...csrfHeaders(), ...init.headers },
  });
}

// The server's refusal is "ERR_CODE: reason"; only the reason is shown.
async function refusal(response: Response): Promise<ApiError> {
  if (response.status === 401) sessionEnded();
  const text = (await response.text().catch(() => "")).trim();
  return new ApiError(response.status, text.replace(/^ERR_\w+:\s*/, "") || response.statusText);
}

async function create(file: File, library?: string): Promise<string> {
  const response = await send(ENDPOINT, {
    method: "POST",
    headers: {
      "Upload-Length": String(file.size),
      "Upload-Metadata":
        `filename ${base64(file.name)},filetype ${base64(file.type)}` +
        (library ? `,library ${base64(library)}` : ""),
    },
  });
  if (response.status !== 201) throw await refusal(response);
  // Only the path: the upload stays on this origin, whatever host the server saw.
  return new URL(response.headers.get("Location") ?? "", window.location.href).pathname;
}

// The offset the server holds, or null when it no longer knows the upload.
async function offsetOf(url: string): Promise<number | null> {
  const response = await send(url, { method: "HEAD" });
  return response.ok ? Number(response.headers.get("Upload-Offset")) : null;
}

async function resumeOrCreate(file: File, key: string, library?: string) {
  const url = recall(key);
  if (url) {
    const offset = await offsetOf(url);
    if (offset !== null) return { url, offset };
  }
  const created = await create(file, library);
  remember(key, created);
  return { url: created, offset: 0 };
}

const worthRetrying = (error: unknown) =>
  !(error instanceof ApiError) || error.status >= 500 || error.status === 423 || error.status === 409;

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

type Progress = (sentBytes: number) => void;

// Sends the chunks from offset on and answers the new asset's ID.
async function chunks(file: File, url: string, offset: number, progress: Progress): Promise<string> {
  for (;;) {
    const response = await send(url, {
      method: "PATCH",
      headers: { "Upload-Offset": String(offset), "Content-Type": "application/offset+octet-stream" },
      body: file.slice(offset, offset + CHUNK_SIZE),
    });
    if (response.status !== 204) throw await refusal(response);
    offset = Number(response.headers.get("Upload-Offset"));
    progress(offset);
    const asset = response.headers.get(ASSET_HEADER);
    if (asset) return asset;
    if (offset >= file.size) throw new ApiError(500, response.statusText);
  }
}

// Uploads a file and answers the ID of the asset it became.
export async function upload(
  file: File,
  progress: Progress = () => undefined,
  library?: string,
): Promise<string> {
  // An upload left unfinished goes on into the library it was started for.
  const key = memoryKey(file) + (library ?? "");
  for (let attempt = 0; ; attempt++) {
    try {
      const { url, offset } = await resumeOrCreate(file, key, library);
      const asset = await chunks(file, url, offset, progress);
      remember(key, null);
      return asset;
    } catch (error) {
      if (!worthRetrying(error)) {
        remember(key, null);
        throw error;
      }
      const delay = RETRY_DELAYS[attempt];
      if (delay === undefined) throw error;
      await wait(delay);
    }
  }
}
