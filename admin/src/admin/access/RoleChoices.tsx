import type { Role } from "./api";
import { toggle } from "./grants";
import { m } from "./messages";

export function Check(props: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="admin-check">
      <input type="checkbox" checked={props.checked} onChange={(e) => props.onChange(e.target.checked)} />
      {props.label}
    </label>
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
