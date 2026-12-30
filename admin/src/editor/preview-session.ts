import { safeUrl } from "../theme/safe-url";
import type { Breakpoint } from "./styles/config";

// Spec: ADR-0041. The logic of the device preview, without a DOM: which widths it offers, and when it
// asks its host for a new link.

export type PreviewLink = { url: string; expires_at: string };

// Saves the draft, then mints a link to it (POST …/entries/{id}/preview). A link covers one revision,
// so the preview asks again after every change.
export type PreviewMint = () => Promise<PreviewLink>;

// Said on the window by a host whose draft changed outside the text: the title, a field.
export const DRAFT_EVENT = "rubrel:draft-changed";

export type PreviewState = { url?: string; loading: boolean; failed: boolean };

export const PREVIEW_DELAY_MS = 500;

// Keeps the preview's link current. Only the answer to the latest request is shown: a link asked for
// before another change covers a revision that no longer exists.
export function previewSession(mint: PreviewMint, publish: (patch: Partial<PreviewState>) => void) {
  let latest = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const stop = () => {
    clearTimeout(timer);
    latest++;
  };
  const refresh = () => {
    stop();
    const request = latest;
    publish({ loading: true });
    mint().then(
      (link) => {
        if (request !== latest) return;
        // Only an http(s) address or a path of this site may become the frame's source.
        const url = safeUrl(link.url);
        publish(url ? { url, loading: false, failed: false } : { loading: false, failed: true });
      },
      () => {
        if (request === latest) publish({ loading: false, failed: true });
      },
    );
  };
  return {
    refresh,
    // After an edit: once typing pauses.
    changed: () => {
      stop();
      timer = setTimeout(refresh, PREVIEW_DELAY_MS);
    },
    dispose: stop,
  };
}

// The widths of ADR 0041: phone, tablet and desktop.
const WIDTHS = [390, 820, 1280];

export type Device = { name: string; title?: string; width: number };

const pixels = (length: string) => parseFloat(length) * (/r?em$/.test(length.trim()) ? 16 : 1);

// One width per breakpoint of the theme (Block-styles.md), so the preview and the inspector's switcher
// choose the same one: the usual device width that falls in the breakpoint's range, or its start.
export function previewDevices(breakpoints: readonly Breakpoint[]): Device[] {
  const ranges = [{ name: "base", title: undefined, minWidth: "0px" }, ...breakpoints];
  return ranges.map(({ name, title, minWidth }, index) => {
    const min = pixels(minWidth);
    const next = ranges[index + 1];
    const max = next ? pixels(next.minWidth) : Infinity;
    const width = WIDTHS.find((usual) => usual >= min && usual < max) ?? (min || max - 1);
    return { name, title, width };
  });
}
