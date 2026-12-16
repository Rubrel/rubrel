import { AdminDialog } from "../modal";
import { Button } from "@/components/ui/button";
import { useState } from "react";
import { m } from "./messages";

// A token or a sign-in code, shown once: it stays in this dialog's state and nowhere else.
export function SecretDialog(props: { title: string; help: string; value: string; onClose: () => void }) {
  const [copied, setCopied] = useState(false);
  return (
    <AdminDialog title={props.title} onClose={props.onClose}>
      <p>{props.help}</p>
      <code className="block rounded-sm bg-muted p-3 font-mono text-sm break-all select-all">
        {props.value}
      </code>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          type="button"

          onClick={() => void navigator.clipboard.writeText(props.value).then(() => setCopied(true))}
        >
          {m("secret.copy")}
        </Button>
        <Button type="button" onClick={props.onClose}>
          {m("secret.done")}
        </Button>
      </div>
      <p role="status">{copied && m("secret.copied")}</p>
    </AdminDialog>
  );
}
