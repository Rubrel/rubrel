import { useEffect, useState } from "react";
import { ApiError } from "./api";
import { m } from "./messages";

// What an error says, its invalid fields included.
export function messagesOf(error: unknown): string[] {
  if (!(error instanceof ApiError)) return [m("session.unreachable")];
  if (error.fields.length === 0) return [error.message];
  return error.fields.map(({ pointer, detail }) =>
    m("errors.field", { field: pointer.replace(/^\/(data\/)?/, ""), detail }),
  );
}

export type Loaded<T> = { data?: T; error?: unknown; reload: () => void; set: (data: T) => void };

// Loads what a screen shows; `key` names it, so another screen of the same kind loads afresh.
export function useLoad<T>(key: string, load: () => Promise<T>): Loaded<T> {
  const [state, setState] = useState<{ key: string; data?: T; error?: unknown }>({ key });
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let current = true;
    load().then(
      (data) => current && setState({ key, data }),
      (error) => current && setState({ key, error }),
    );
    return () => {
      current = false;
    };
    // The key says when to load again; `load` is a new function at each render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, attempt]);
  const fresh = state.key === key ? state : { key };
  return {
    data: fresh.data,
    error: fresh.error,
    reload: () => {
      setState({ key });
      setAttempt((n) => n + 1);
    },
    set: (data) => setState({ key, data }),
  };
}
