import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { createRoot } from "react-dom/client";
import { m } from "./messages";

// Asks before something is lost or taken away; resolves with the answer.
export function ask(question: string): Promise<boolean> {
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  return new Promise((resolve) => {
    const answer = (yes: boolean) => {
      resolve(yes);
      root.unmount();
      host.remove();
    };
    root.render(
      <AlertDialog open onOpenChange={(open) => !open && answer(false)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{m("confirm.title")}</AlertDialogTitle>
            <AlertDialogDescription>{question}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{m("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction onClick={() => answer(true)}>{m("confirm.yes")}</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>,
    );
  });
}
