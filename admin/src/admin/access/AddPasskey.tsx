import { Button } from "@/components/ui/button";
import { useEffect, useState, type FormEvent } from "react";
import { m as common } from "../messages";
import { TextField } from "../ui";
import { m } from "./messages";
import { addPasskey, enabled } from "./passkey";
import { useAction } from "./Reauth";

// Adds a passkey of one's own; the first factor of an account comes with recovery codes.
export function AddPasskey({ onAdded }: { onAdded: (codes: string[]) => void }) {
  const [available, setAvailable] = useState<boolean>();
  const [name, setName] = useState("");
  const action = useAction();
  useEffect(() => void enabled().then(setAvailable, () => setAvailable(false)), []);
  const add = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      const made = await addPasskey(name);
      setName("");
      onAdded(made.recovery_codes);
    });
  };
  if (available === undefined) return null;
  if (!available) return <p className="text-xs text-muted-foreground">{m("passkeys.off")}</p>;
  return (
    <form
      onSubmit={add}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full rounded-md border bg-card p-5"
      aria-labelledby="new-passkey"
    >
      <h3 id="new-passkey">{m("passkeys.new")}</h3>
      <TextField
        label={common("common.name")}
        help={m("passkeys.name.help")}
        required
        maxLength={100}
        value={name}
        onValue={setName}
      />
      {action.feedback}
      <Button type="submit" disabled={action.busy}>
        {m("passkeys.add")}
      </Button>
    </form>
  );
}
