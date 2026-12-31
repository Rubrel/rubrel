import { Button } from "@/components/ui/button";
import { useState } from "react";
import { dateTime, userPath } from "../access/api";
import { useAction } from "../access/Reauth";
import { request } from "../api";
import { confirmAction } from "../confirm";
import { useLoad } from "../load";
import { Pending } from "../ui";
import { CodesDialog } from "./CodesDialog";
import { EnrolApp } from "./EnrolApp";
import { w } from "./factor-words";

type State = { since: string | null; recovery_codes: number; required: boolean };

// The authenticator app of an account and what is left of its recovery codes. One's own is added,
// replaced and removed here; another account's is only removed, for someone who lost it.
export default function SecondFactor({ user, own }: { user: string; own: boolean }) {
  const path = `${userPath(user)}/second-factor`;
  const fetch = () => request<State>("GET", path);
  const load = useLoad(path, fetch);
  const refresh = () => void fetch().then(load.set);
  const [codes, setCodes] = useState<string[]>([]);
  const action = useAction();
  const state = load.data;
  const remove = async () => {
    if (!(await confirmAction(w(own ? "app.remove.confirm" : "app.remove.other")))) return;
    action.run(async () => {
      await request("DELETE", path);
      refresh();
    });
  };
  const renew = () =>
    action.run(async () => {
      const made = await request<{ recovery_codes: string[] }>("POST", "/admin/recovery-codes", {});
      setCodes(made.recovery_codes);
      refresh();
    });
  return (
    <section className="admin-section" aria-labelledby="factor-title">
      <h2 id="factor-title">{w("app.title")}</h2>
      {!state ? (
        <Pending load={load} />
      ) : (
        <>
          <p>
            {state.since
              ? w(own ? "app.since" : "app.since.other", { date: dateTime(state.since) })
              : w("app.none")}{" "}
            {own && state.required && w("app.required")}
          </p>
          {state.recovery_codes > 0 && <p>{w("codes.left", { count: state.recovery_codes })}</p>}
          {own && (
            <EnrolApp
              replace={!!state.since}
              onAdded={(made) => {
                setCodes(made);
                refresh();
              }}
            />
          )}
          {action.feedback}
          <div className="flex flex-wrap gap-2">
            {state.since && (
              <Button variant="outline" type="button" onClick={remove}>
                {w("app.remove")}
              </Button>
            )}
            {own && (
              <Button variant="outline" type="button" onClick={renew}>
                {w("codes.renew")}
              </Button>
            )}
          </div>
        </>
      )}
      <CodesDialog codes={codes} onClose={() => setCodes([])} />
    </section>
  );
}
