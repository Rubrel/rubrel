import { Button } from "@/components/ui/button";
import { useState } from "react";
import { AddPasskey } from "../access/AddPasskey";
import { Heading } from "../ui";
import { CodesDialog } from "./CodesDialog";
import { EnrolApp } from "./EnrolApp";
import { w } from "./factor-words";
import "../access/access.css";

// All that an account which needs a second factor and has none can do: add one (ADR 0096). The server
// refuses the rest.
export default function EnrolScreen(props: { onDone: () => void; onSignOut: () => void }) {
  const [codes, setCodes] = useState<string[]>([]);
  // The recovery codes are read before the admin opens.
  const added = (made: string[]) => (made.length ? setCodes(made) : props.onDone());
  return (
    <main className="admin-sign-in">
      <Heading>{w("due.title")}</Heading>
      <p className="max-w-md">{w("due.help")}</p>
      <AddPasskey onAdded={added} />
      <EnrolApp onAdded={added} />
      <Button variant="ghost" type="button" onClick={props.onSignOut}>
        {w("due.signOut")}
      </Button>
      <CodesDialog codes={codes} onClose={props.onDone} />
    </main>
  );
}
