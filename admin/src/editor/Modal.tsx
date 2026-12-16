import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import { useEffect, useId, useRef, type ReactNode } from "react";

// The shadcn dialog, for what is opened from a key or a button that may be gone by the time it closes:
// the focus goes back to where it was, and a dialog with a field starts in it.
export function Modal(props: {
  className?: string;
  label?: string;
  labelledBy?: string;
  onClose: () => void;
  children: ReactNode;
}) {
  const popup = useRef<HTMLDivElement>(null);
  const previous = useRef(document.activeElement as HTMLElement | null);
  useEffect(() => {
    const back = previous.current;
    return () => back?.focus();
  }, []);
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent
        ref={popup}
        aria-label={props.label}
        aria-labelledby={props.labelledBy}
        className={props.className}
        initialFocus={() => popup.current?.querySelector("input") ?? true}
      >
        {props.children}
      </DialogContent>
    </Dialog>
  );
}

// A sheet of reference text: a title, a close button and a scrollable body, reachable by keyboard.
export function Sheet(props: { title: string; close: string; onClose: () => void; children: ReactNode }) {
  const titleId = useId();
  return (
    <Modal labelledBy={titleId} onClose={props.onClose} className="max-h-[85dvh] gap-0 p-0 sm:max-w-2xl">
      <div className="flex items-center justify-between border-b px-4 py-3">
        <DialogTitle id={titleId} className="font-display text-heading">
          {props.title}
        </DialogTitle>
        <Button variant="ghost" size="sm" onClick={props.onClose}>
          {props.close}
        </Button>
      </div>
      <div
        tabIndex={0}
        aria-labelledby={titleId}
        role="region"
        className="max-h-[70dvh] overflow-y-auto px-4 py-3"
      >
        {props.children}
      </div>
    </Modal>
  );
}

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
