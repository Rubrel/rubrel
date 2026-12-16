import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { ReactNode } from "react";

// A dialog of the admin's screens: open while it is drawn, closed by Escape or the backdrop unless it
// must be answered, and the focus goes back to where it was.
export function AdminDialog(props: {
  title: string;
  open?: boolean;
  onClose?: () => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <Dialog open={props.open ?? true} onOpenChange={(open) => !open && props.onClose?.()}>
      <DialogContent className={props.className}>
        <DialogHeader>
          <DialogTitle>{props.title}</DialogTitle>
        </DialogHeader>
        {props.children}
      </DialogContent>
    </Dialog>
  );
}
