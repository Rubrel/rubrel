import { Button } from "@/components/ui/button";
import type { Editor } from "@tiptap/core";
import { useCallback, useEffect, useRef, useState } from "react";
import { t } from "../i18n";
import type { PanelProps } from "./panels";
import {
  DRAFT_EVENT,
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

type Shot = { url: string; src: string };

// The page at the device's width, scaled down to the room there is: its media queries answer to the
// frame's width, which the scale does not change. The page shown stays until the next one has loaded.
function Frame(props: { shots: Shot[]; width: number; onLoad: (shot: Shot) => void; onPlace: Place }) {
  const { shots, width, onLoad, onPlace } = props;
  const box = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState({ width: 0, height: 0 });
  useEffect(() => {
    const observer = new ResizeObserver((entries) => {
      entries.forEach(({ contentRect }) => setRoom({ width: contentRect.width, height: contentRect.height }));
    });
    if (box.current) observer.observe(box.current);
    // Where the page shown is scrolled to, said by the page itself (core/render/preview.js): a number, and
    // from that frame alone.
    const onMessage = ({ source, data }: MessageEvent) => {
      if (source !== box.current?.querySelector("iframe")?.contentWindow) return;
      if (data?.type === "rubrel:preview-scroll" && Number.isFinite(data.y)) onPlace(Math.round(data.y));
    };
    window.addEventListener("message", onMessage);
    return () => {
      observer.disconnect();
      window.removeEventListener("message", onMessage);
    };
  }, [onPlace]);
  const scale = Math.min(1, room.width / width);
  return (
    <div ref={box} className="rubrel-device-room">
      {/* A new link is a new frame: navigating one would add to the editor's history. Scripts only, in
          an opaque origin: the page reads nothing of the admin and can neither navigate it, submit a
          form nor open a window. */}
      {shots.map((shot, index) => (
        <iframe
          key={shot.url}
          src={shot.src}
          title={t("editor.preview.frame")}
          sandbox="allow-scripts"
          referrerPolicy="no-referrer"
          className="rubrel-device-frame"
          onLoad={() => onLoad(shot)}
          style={{
            width,
            height: scale > 0 ? room.height / scale : 0,
            left: Math.max(0, (room.width - width * scale) / 2),
            transform: `scale(${scale})`,
            visibility: index ? "hidden" : undefined,
          }}
        />
      ))}
    </div>
  );
}

type Place = (y: number) => void;

function useLink(editor: Editor, mint: PreviewMint) {
  const [state, setState] = useState<PreviewState>({ loading: true, failed: false });
  // The page shown, then the one that loads behind it.
  const [shots, setShots] = useState<Shot[]>([]);
  const place = useRef(0);
  const refresh = useRef<() => void>(() => undefined);
  // The host may pass a new function at each render; the session calls the current one.
  const current = useRef(mint);
  useEffect(() => {
    current.current = mint;
  }, [mint]);
  useEffect(() => {
    const session = previewSession(
      () => current.current(),
      ({ url, ...patch }) => {
        setState((previous) => ({ ...previous, ...patch }));
        if (!url) return;
        const src = place.current > 0 ? `${url}#rubrel-y=${place.current}` : url;
        setShots((now) => {
          const same = now.filter((shot) => shot.url === url);
          return same.length ? same : [...now.slice(0, 1), { url, src }];
        });
      },
    );
    refresh.current = session.refresh;
    editor.on("update", session.changed);
    // What the page shows beside the text: the title and the fields, which the host holds.
    window.addEventListener(DRAFT_EVENT, session.changed);
    session.refresh();
    return () => {
      editor.off("update", session.changed);
      window.removeEventListener(DRAFT_EVENT, session.changed);
      session.dispose();
    };
  }, [editor]);
  const onPlace = useCallback<Place>((y) => {
    place.current = y;
  }, []);
  return {
    ...state,
    shots,
    onPlace,
    onLoad: (shot: Shot) => setShots((now) => now.slice(Math.max(0, now.indexOf(shot)))),
    refresh: () => refresh.current(),
  };
}

function DevicePreview(props: PanelProps & { preview: PreviewMint }) {
  const { shots, loading, failed, refresh, onLoad, onPlace } = useLink(props.editor, props.preview);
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
        {loading || shots.length > 1 ? t("editor.preview.loading") : ""}
      </p>
      {failed && (
        <p role="alert">
          {t("editor.preview.failed")}{" "}
          <Button variant="outline" type="button" onClick={refresh}>
            {t("editor.preview.retry")}
          </Button>
        </p>
      )}
      {shots.length > 0 && <Frame shots={shots} width={device.width} onLoad={onLoad} onPlace={onPlace} />}
    </div>
  );
}

export default function PreviewPanel({ preview, ...props }: PanelProps) {
  if (!preview)
    return <p className="rubrel-panel-body text-muted-foreground">{t("editor.preview.unavailable")}</p>;
  return <DevicePreview {...props} preview={preview} />;
}
