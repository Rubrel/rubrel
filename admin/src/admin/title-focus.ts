import { useEffect } from "react";

// For a screen whose title waits for what it names: the focus goes to it once it is there.
export function useTitleFocus() {
  useEffect(() => document.querySelector<HTMLElement>("[data-screen-title]")?.focus(), []);
}
