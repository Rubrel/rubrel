import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { useState, type FormEvent } from "react";
import { rolePath, type Role } from "../access/api";
import { useAction } from "../access/Reauth";
import { request } from "../api";
import { Labelled } from "../ui";
import { w } from "./factor-words";

const CHOICES: Record<string, boolean | null> = { default: null, on: true, off: false };

// Whether the holders of a role need a second factor. Saved apart from the role: it takes the right to
// manage the settings.
export default function RoleFactor({ role }: { role: Role }) {
  const chosen = role.second_factor;
  const [value, setValue] = useState(chosen === null ? "default" : chosen ? "on" : "off");
  const [saved, setSaved] = useState(false);
  const action = useAction();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setSaved(false);
    action.run(async () => {
      await request("PUT", `${rolePath(role.handle)}/second-factor`, { required: CHOICES[value] });
      setSaved(true);
    });
  };
  // What the default gives is known only while the role follows it.
  const followed =
    chosen === null ? (role.needs_second_factor ? "role.default.on" : "role.default.off") : "role.default";
  return (
    <form onSubmit={submit} className="admin-wide-form">
      <Labelled label={w("role.label")} help={w("role.help")}>
        {(control) => (
          <NativeSelect {...control} value={value} onChange={(event) => setValue(event.target.value)}>
            <NativeSelectOption value="default">{w(followed)}</NativeSelectOption>
            <NativeSelectOption value="on">{w("role.on")}</NativeSelectOption>
            <NativeSelectOption value="off">{w("role.off")}</NativeSelectOption>
          </NativeSelect>
        )}
      </Labelled>
      {action.feedback}
      <Button variant="outline" type="submit" disabled={action.busy}>
        {w("role.save")}
      </Button>
      <p role="status">{saved && w("role.saved")}</p>
    </form>
  );
}
