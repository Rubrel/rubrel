import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { useState } from "react";
import { format } from "../../i18n";
import { useAction } from "../access/Reauth";
import { request } from "../api";
import { useLoad } from "../load";

// Words of its own: the catalog of passwords is not fetched for three of them.
const en = {
  title: "Signing in",
  passwords: "Let people sign in with a password",
  help: "Off by default. Passkeys are safer: a password can be guessed, reused or typed on a false site. People choose theirs in their profile. Turning this off ends the sessions passwords opened.",
};

// Whether the site signs people in with passwords (ADR 0097), for those who manage its settings.
export default function SiteSignIn() {
  const load = useLoad("sign-in", () => request<{ passwords: boolean }>("POST", "/auth/methods", {}));
  const [turned, setTurned] = useState<boolean>();
  const action = useAction();
  if (!load.data) return null;
  const turn = (passwords: boolean) =>
    action.run(async () => {
      await request("PUT", "/admin/sign-in", { passwords });
      setTurned(passwords);
    });
  return (
    <section className="admin-section" aria-labelledby="signing-in-title">
      <h2 id="signing-in-title">{format(en.title)}</h2>
      <Label>
        <Checkbox
          aria-describedby="signing-in-help"
          checked={turned ?? load.data.passwords}
          onCheckedChange={turn}
        />
        {format(en.passwords)}
      </Label>
      <p id="signing-in-help" className="max-w-xl text-xs text-muted-foreground">
        {format(en.help)}
      </p>
      {action.feedback}
    </section>
  );
}
