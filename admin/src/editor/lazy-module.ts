import { useEffect, useSyncExternalStore } from "react";

// A module loaded on demand that renders synchronously once it is there. React.lazy suspends on its
// first render even when the chunk is already loaded, so a control would flash in a frame late and
// a field could miss the focus; this one is read from memory once loaded. The editor preloads its
// lazy controls when the browser is idle (preloadWhenIdle), so they are there by the first click.
export type LazyModule<T> = {
  // Starts loading (once; again after a failure) and resolves with the module.
  load: () => Promise<T>;
  // The module, or undefined while it loads: the caller renders without it, and renders again
  // when it arrives. Starts loading if nothing did.
  use: () => T | undefined;
  // The module if it is already loaded, outside React (an event handler that cannot wait).
  get: () => T | undefined;
};

export function lazyModule<T>(importer: () => Promise<T>): LazyModule<T> {
  let loaded: T | undefined;
  let pending: Promise<T> | undefined;
  const listeners = new Set<() => void>();
  const load = () =>
    (pending ??= importer().then(
      (module) => {
        loaded = module;
        listeners.forEach((listener) => listener());
        return module;
      },
      (error: unknown) => {
        // A failed fetch (offline, new deployment) is tried again on the next use.
        pending = undefined;
        throw error;
      },
    ));
  const subscribe = (listener: () => void) => {
    listeners.add(listener);
    return () => listeners.delete(listener);
  };
  const snapshot = () => loaded;
  return {
    load,
    get: snapshot,
    use() {
      const module = useSyncExternalStore(subscribe, snapshot, snapshot);
      useEffect(() => {
        if (!loaded) load().catch(() => undefined);
      }, []);
      return module;
    },
  };
}

// Loads modules when the browser has nothing else to do, so that the first use does not wait.
export function preloadWhenIdle(...modules: LazyModule<unknown>[]): () => void {
  const run = () => modules.forEach((module) => void module.load().catch(() => undefined));
  if (typeof requestIdleCallback === "function") {
    const handle = requestIdleCallback(run, { timeout: 2000 });
    return () => cancelIdleCallback(handle);
  }
  const handle = setTimeout(run, 200);
  return () => clearTimeout(handle);
}
