import { useSyncExternalStore } from "react";

const narrow = () => window.matchMedia("(max-width: 767px)");

function subscribe(changed: () => void) {
  const query = narrow();
  query.addEventListener("change", changed);
  return () => query.removeEventListener("change", changed);
}

// Below the `md` breakpoint, where the sidebar is a sheet.
export const useIsMobile = () => useSyncExternalStore(subscribe, () => narrow().matches);
