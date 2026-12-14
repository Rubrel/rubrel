import { useEffect, useId, useRef, type KeyboardEvent, type ReactNode } from "react";

// A modal dialog on the native element: the rest of the page is inert, Escape or a click on the
// backdrop closes it, and the focus goes back to where it was.
export function Modal(props: {
  className: string;
  label?: string;
  labelledBy?: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null;
    dialog.current?.showModal();
    // A dialog with a field starts in it, not on whatever focusable comes first.
    dialog.current?.querySelector("input")?.focus();
    return () => previous?.focus();
  }, []);

  // Tab and Shift+Tab cycle inside the dialog instead of leaving for the browser's own controls.
  const trapTab = (event: KeyboardEvent<HTMLDialogElement>) => {
    if (event.key !== "Tab") return;
    const stops = [...event.currentTarget.querySelectorAll<HTMLElement>("input, button, [tabindex='0']")];
    const edge = event.shiftKey ? stops[0] : stops[stops.length - 1];
    if (document.activeElement === edge) {
      event.preventDefault();
      (event.shiftKey ? stops[stops.length - 1] : stops[0])?.focus();
    }
  };

  return (
    <dialog
      ref={dialog}
      aria-label={props.label}
      aria-labelledby={props.labelledBy}
      className={props.className}
      onCancel={(event) => {
        event.preventDefault();
        props.onClose();
      }}
      onKeyDown={trapTab}
      onClick={(event) => event.target === event.currentTarget && props.onClose()}
    >
      {props.children}
    </dialog>
  );
}

// A sheet of reference text: a title, a close button and a scrollable body, reachable by keyboard.
export function Sheet(props: { title: string; close: string; onClose: () => void; children: ReactNode }) {
  const titleId = useId();
  return (
    <Modal
      labelledBy={titleId}
      onClose={props.onClose}
      className="m-auto max-h-[80vh] w-[min(40rem,90vw)] rounded-sm border border-border bg-card p-0 text-foreground backdrop:bg-foreground/40"
    >
      <div className="flex items-center justify-between border-b border-border px-4 py-2">
        <h2 id={titleId} className="font-display text-heading">
          {props.title}
        </h2>
        <button
          type="button"
          className="rounded-sm px-2 py-1 text-sm hover:bg-accent"
          onClick={props.onClose}
        >
          {props.close}
        </button>
      </div>
      <div
        tabIndex={0}
        aria-labelledby={titleId}
        role="region"
        className="max-h-[65vh] overflow-y-auto px-4 py-3"
      >
        {props.children}
      </div>
    </Modal>
  );
}

const kbdClass = "rounded-sm border border-border bg-muted px-1.5 py-0.5 font-mono text-xs";

export const Kbd = ({ children }: { children: string }) => <kbd className={kbdClass}>{children}</kbd>;

// A titled list of names and the keys for each.
export function KeyList(props: { title: string; rows: { label: string; keys: string[] }[] }) {
  return (
    <section className="mb-4">
      <h3 className="mb-1 font-medium">{props.title}</h3>
      <dl className="grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-sm">
        {props.rows.map((row) => (
          <div key={row.label} className="contents">
            <dt>{row.label}</dt>
            <dd className="flex gap-1">
              {row.keys.map((key) => (
                <Kbd key={key}>{key}</Kbd>
              ))}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
