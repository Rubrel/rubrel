import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import type { Role } from "./api";
import { toggle } from "./grants";
import { m } from "./messages";

export function Check(props: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <Label>
      <Checkbox checked={props.checked} onCheckedChange={(checked) => props.onChange(checked)} />
      {props.label}
    </Label>
  );
}

export function RoleChoices(props: {
  roles: Role[];
  chosen: string[];
  onChange: (chosen: string[]) => void;
}) {
  return (
    <fieldset className="admin-choices">
      <legend>{m("users.roles.legend")}</legend>
      {props.roles.map((r) => (
        <Check
          key={r.handle}
          label={r.name}
          checked={props.chosen.includes(r.handle)}
          onChange={(on) => props.onChange(toggle(props.chosen, r.handle, on))}
        />
      ))}
    </fieldset>
  );
}

// The one action of a table row: its accessible name says which row it acts on.
export function RowButton(props: { label: string; text: string; onClick: () => void }) {
  return (
    <Button variant="outline" type="button" aria-label={props.label} onClick={props.onClick}>
      {props.text}
    </Button>
  );
}
