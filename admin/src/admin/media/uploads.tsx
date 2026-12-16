import { useState } from "react";
import { ApiError } from "../api";
import { mm } from "./media-messages";
import { upload } from "./upload";

type State = {
  id: number;
  name: string;
  percent: number;
  done?: boolean;
  failure?: string;
  duplicates?: number;
};

let sequence = 0;

const reasonOf = (error: unknown) => (error instanceof ApiError ? error.message : mm("media.failed.network"));

function line({ name, percent, done, failure, duplicates }: State) {
  if (failure) return mm("media.failed", { name, reason: failure });
  if (done && duplicates) return mm("media.uploaded.duplicate", { name, count: duplicates });
  return done ? mm("media.uploaded", { name }) : mm("media.uploading", { name, percent });
}

// Uploads the files handed to it, one after another per call, and says how each goes.
export function useUploads<T extends { duplicates?: string[] }>(
  uploaded: (id: string) => Promise<T>,
  then?: (result: T) => void,
  library?: string,
) {
  const [states, setStates] = useState<State[]>([]);
  const change = (id: number, state: Partial<State>) =>
    setStates((all) => all.map((s) => (s.id === id ? { ...s, ...state } : s)));

  const one = async (file: File, id: number) => {
    if (file.size === 0) return change(id, { failure: mm("media.failed.empty") });
    try {
      const progress = (sent: number) => change(id, { percent: Math.floor((sent / file.size) * 100) });
      const asset = await upload(file, progress, library);
      change(id, { percent: 100, done: true });
      // Awaited on its own: `then?.(await …)` would skip the reload when nothing follows it.
      const result = await uploaded(asset);
      change(id, { duplicates: result.duplicates?.length });
      then?.(result);
    } catch (error) {
      change(id, { failure: reasonOf(error) });
    }
  };

  const add = (files: File[]) => {
    const queued = files.map((file) => ({ file, id: ++sequence }));
    if (queued.length === 0) return;
    setStates((all) => [
      ...all.filter((s) => !s.done && !s.failure),
      ...queued.map(({ file, id }) => ({ id, name: file.name, percent: 0 })),
    ]);
    void queued.reduce((before, { file, id }) => before.then(() => one(file, id)), Promise.resolve());
  };

  const status = (
    <ul className="media-uploads" aria-live="polite">
      {states.map((state) => (
        <li key={state.id} className={state.failure ? "text-destructive" : undefined}>
          {line(state)}
        </li>
      ))}
    </ul>
  );
  return { add, status };
}
