import { Button } from "@/components/ui/button";
import { lazy, Suspense, useState, type FormEvent } from "react";
import { useAction } from "../access/Reauth";
import { request } from "../api";
import { m as common } from "../messages";
import { TextField } from "../ui";
import { w } from "./factor-words";

const Qr = lazy(() => import("./Qr"));

type Enrolment = { secret: string; uri: string };

// Easier to type from the screen to the phone; apps ignore the spaces.
const inFours = (secret: string) => secret.replace(/(.{4})(?=.)/g, "$1 ");

// Adds an authenticator app, or replaces the one in use: the server draws a secret, and puts it in use
// once the app shows a right code. The secret stays in this component and goes with it.
export function EnrolApp(props: { replace?: boolean; onAdded: (codes: string[]) => void }) {
  const [app, setApp] = useState<Enrolment | null>(null);
  const [code, setCode] = useState("");
  const action = useAction();
  const begin = () =>
    action.run(async () => {
      setCode("");
      setApp(await request<Enrolment>("POST", "/admin/second-factor", {}));
    });
  const confirm = (event: FormEvent) => {
    event.preventDefault();
    action.run(async () => {
      const made = await request<{ recovery_codes: string[] }>("POST", "/admin/second-factor/confirm", {
        code,
      });
      setApp(null);
      props.onAdded(made.recovery_codes);
    });
  };
  if (!app)
    return (
      <>
        {action.feedback}
        <Button variant="outline" type="button" disabled={action.busy} onClick={begin}>
          {w(props.replace ? "app.replace" : "app.add")}
        </Button>
      </>
    );
  return (
    <form
      onSubmit={confirm}
      aria-label={w("app.add")}
      className="flex w-full max-w-md flex-col items-start gap-4 rounded-md border bg-card p-5 [&>div]:w-full"
    >
      <p>{w("app.scan")}</p>
      <Suspense fallback={<span className="size-52" />}>
        <Qr value={app.uri} label={w("app.qr")} />
      </Suspense>
      <p className="text-xs text-muted-foreground">{w("app.key")}</p>
      <code className="block rounded-sm bg-muted p-3 font-mono text-sm select-all">
        {inFours(app.secret)}
      </code>
      <TextField
        label={w("app.code")}
        inputMode="numeric"
        autoComplete="one-time-code"
        required
        autoFocus
        value={code}
        onValue={setCode}
      />
      {action.feedback}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={action.busy}>
          {w("app.confirm")}
        </Button>
        <Button variant="outline" type="button" onClick={() => setApp(null)}>
          {common("common.cancel")}
        </Button>
      </div>
    </form>
  );
}
