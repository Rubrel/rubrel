import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { ReactNode } from "react";

// A dialog of the admin's screens: open while it is drawn, closed by Escape or the backdrop unless it
// must be answered, and the focus goes back to where it was.
export function AdminDialog(props: {
  title: string;
  open?: boolean;
  // The name of a close button beside the title, for a dialog with no button of its own to leave by.
  close?: string;
  onClose?: () => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <Dialog open={props.open ?? true} onOpenChange={(open) => !open && props.onClose?.()}>
      <DialogContent className={props.className}>
        <DialogHeader className="flex-row items-center justify-between gap-3">
          <DialogTitle>{props.title}</DialogTitle>
          {props.close && (
            <Button variant="ghost" size="sm" onClick={props.onClose}>
              {props.close}
            </Button>
          )}
        </DialogHeader>
        {props.children}
      </DialogContent>
    </Dialog>
  );
}
