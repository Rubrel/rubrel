import { useSyncExternalStore } from "react";

// What editors choose for how the editor looks and works (K9, G1 to G11): the writing modes and the
// preferences dialog's settings. Kept in this browser, shared by every editor on the page, and
// applied as attributes of the workspace (BlockEditor), so the modes are CSS and cost no code.
export type Preferences = {
  // The block toolbar sits under the top bar instead of above the block (G2).
  topToolbar: boolean;
  // The blocks other than the current one are dimmed (G3).
  spotlight: boolean;
  // The chrome steps aside; it comes back on hover and on focus (G4).
  distractionFree: boolean;
  // The block path under the page (G9).
  blockPath: boolean;
  // The list view stays open (G10).
  listView: boolean;
  // The top bar's buttons show their names (G7).
  labels: boolean;
  // Blocks left out of the inserter and the slash menu, by name (G11).
  hidden: string[];
};

const KEY = "rubrel.editor.preferences";
const DEFAULTS: Preferences = {
  topToolbar: false,
  spotlight: false,
  distractionFree: false,
  blockPath: true,
  listView: false,
  labels: false,
  hidden: [],
};

// Storage may be refused (private mode, quota) or hold anything: the defaults apply then, value by
// value, so a stored text never becomes a mode.
function read(): Preferences {
  try {
    const stored = JSON.parse(localStorage.getItem(KEY) ?? "{}") as Record<string, unknown>;
    const merged = { ...DEFAULTS } as Record<string, unknown>;
    for (const [name, fallback] of Object.entries(DEFAULTS)) {
      const value = stored[name];
      if (typeof value === typeof fallback && (name !== "hidden" || Array.isArray(value)))
        merged[name] = value;
    }
    return merged as Preferences;
  } catch {
    return DEFAULTS;
  }
}

let current = read();
const listeners = new Set<() => void>();

export const preferences = () => current;

export function setPreference<Name extends keyof Preferences>(name: Name, value: Preferences[Name]) {
  current = { ...current, [name]: value };
  try {
    localStorage.setItem(KEY, JSON.stringify(current));
  } catch {
    // Kept for this visit only.
  }
  listeners.forEach((listener) => listener());
}

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => listeners.delete(listener);
};

export const usePreferences = () => useSyncExternalStore(subscribe, preferences, preferences);
