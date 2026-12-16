import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import type { Session } from "./api";
import { m } from "./messages";
import { SignInForm } from "./SignIn";

// A session that ends while working: the screen stays under this, and nothing but signing in again or
// giving the changes up closes it (Escape would only leave a screen that can no longer save).
export default function ExpiredDialog(props: {
  onSignedIn: (session: Session) => void;
  onDiscard: () => void;
}) {
  return (
    <Dialog open>
      <DialogContent>
        <DialogTitle className="text-sm font-normal">{m("session.expired")}</DialogTitle>
        <SignInForm onSignedIn={props.onSignedIn} />
        <Button variant="outline" onClick={props.onDiscard}>
          {m("session.discard")}
        </Button>
      </DialogContent>
    </Dialog>
  );
}
