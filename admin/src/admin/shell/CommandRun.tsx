import { useEffect, useRef, useState } from "react";
import { s } from "./messages";

// Spec: F-RECH-01, F-IA-06, ADR 0056.
// Confirms a destructive command, runs it, and says what happened in a live region. The screen shows the
// entry as it was: once the palette is closed after a change, it is read again.
export type Done = { text: string; changed: boolean };
type Props = { label: string; destructive: boolean; act: () => Promise<Done>; onClose: () => void };

export function CommandRun(props: Props) {
  const [running, setRunning] = useState(!props.destructive);
  const [done, setDone] = useState<Done | null>(null);
  // Once: React runs an effect twice in development, and a command writes.
  const started = useRef(false);
  useEffect(() => {
    if (!running || started.current) return;
    started.current = true;
    void props.act().then(setDone);
  }, [running, props]);
  useEffect(() => {
    if (!done?.changed) return;
    const at = window.location.hash;
    return () => {
      if (window.location.hash === at) window.location.reload();
    };
  }, [done]);
  return (
    <>
      <div className="shell-palette-head">
        {running ? (
          <button type="button" className="admin-button" autoFocus onClick={props.onClose}>
            {s("palette.close")}
          </button>
        ) : (
          <>
            <button type="button" className="admin-button" autoFocus onClick={props.onClose}>
              {s("palette.cancel")}
            </button>
            <button
              type="button"
              className="admin-button"
              aria-describedby="palette-run"
              onClick={() => setRunning(true)}
            >
              {s("palette.confirmYes")}
            </button>
          </>
        )}
      </div>
      <p id="palette-run" role="status" className="shell-status">
        {done?.text ?? s(running ? "palette.working" : "palette.confirm", { title: props.label })}
      </p>
    </>
  );
}
