import { Button } from "@/components/ui/button";
import type { Editor } from "@tiptap/core";
import { useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import type { PanelProps } from "./panels";
import {
  previewDevices,
  previewSession,
  type Device,
  type PreviewMint,
  type PreviewState,
} from "./preview-session";
import { DEFAULT_BREAKPOINTS } from "./styles/config";

// Spec: ADR-0041, docs/specs/Rendering.md milestone 11 (F-EDIT-06): the draft, rendered by the site's
// engine, in a real viewport at each screen size.

const DEVICE_NAMES = {
  base: "editor.preview.phone",
  md: "editor.preview.tablet",
  lg: "editor.preview.desktop",
} as const;

// The page at the device's width, scaled down to the room there is: its media queries answer to the
// frame's width, which the scale does not change.
function Frame({ url, width }: { url: string; width: number }) {
  const box = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState({ width: 0, height: 0 });
  useEffect(() => {
    const observer = new ResizeObserver((entries) => {
      entries.forEach(({ contentRect }) => setRoom({ width: contentRect.width, height: contentRect.height }));
    });
    if (box.current) observer.observe(box.current);
    return () => observer.disconnect();
  }, []);
  const scale = Math.min(1, room.width / width);
  return (
    <div ref={box} className="rubrel-device-room">
      {/* A new link is a new frame: navigating one would add to the editor's history. Scripts only, in
          an opaque origin: the page reads nothing of the admin and can neither navigate it, submit a
          form nor open a window. */}
      <iframe
        key={url}
        src={url}
        title={t("editor.preview.frame")}
        sandbox="allow-scripts"
        referrerPolicy="no-referrer"
        className="rubrel-device-frame"
        style={{
          width,
          height: scale > 0 ? room.height / scale : 0,
          left: Math.max(0, (room.width - width * scale) / 2),
          transform: `scale(${scale})`,
        }}
      />
    </div>
  );
}

function useLink(editor: Editor, mint: PreviewMint) {
  const [state, setState] = useState<PreviewState>({ loading: true, failed: false });
  const refresh = useRef<() => void>(() => undefined);
  // The host may pass a new function at each render; the session calls the current one.
  const current = useRef(mint);
  useEffect(() => {
    current.current = mint;
  }, [mint]);
  useEffect(() => {
    const session = previewSession(
      () => current.current(),
      (patch) => setState((previous) => ({ ...previous, ...patch })),
    );
    refresh.current = session.refresh;
    editor.on("update", session.changed);
    session.refresh();
    return () => {
      editor.off("update", session.changed);
      session.dispose();
    };
  }, [editor]);
  return { ...state, refresh: () => refresh.current() };
}

function DevicePreview(props: PanelProps & { preview: PreviewMint }) {
  const { url, loading, failed, refresh } = useLink(props.editor, props.preview);
  const devices = previewDevices(props.styles?.config.breakpoints ?? DEFAULT_BREAKPOINTS);
  const device = devices.find((d) => d.name === props.breakpoint) ?? (devices[0] as Device);
  const name = ({ name: id, title }: Device) =>
    title ?? (id in DEVICE_NAMES ? t(DEVICE_NAMES[id as keyof typeof DEVICE_NAMES]) : id);
  return (
    <div className="rubrel-device">
      <div role="group" aria-label={t("editor.styles.screenSize")} className="rubrel-device-sizes">
        {devices.map((d) => (
          <Button
            variant="outline"
            key={d.name}
            type="button"

            aria-pressed={d === device}
            onClick={() => props.onBreakpoint(d.name)}
          >
            {t("editor.preview.device", { name: name(d), width: d.width })}
          </Button>
        ))}
      </div>
      <p role="status" className="text-muted-foreground">
        {loading ? t("editor.preview.loading") : ""}
      </p>
      {failed && (
        <p role="alert">
          {t("editor.preview.failed")}{" "}
          <Button variant="outline" type="button" onClick={refresh}>
            {t("editor.preview.retry")}
          </Button>
        </p>
      )}
      {url && <Frame url={url} width={device.width} />}
    </div>
  );
}

export default function PreviewPanel({ preview, ...props }: PanelProps) {
  if (!preview)
    return <p className="rubrel-panel-body text-muted-foreground">{t("editor.preview.unavailable")}</p>;
  return <DevicePreview {...props} preview={preview} />;
}
