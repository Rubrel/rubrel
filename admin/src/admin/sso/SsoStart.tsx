import { Button } from "@/components/ui/button";
import { useEffect, useEffectEvent, useState } from "react";
import { Problems } from "../ui";
import { w } from "./sso-words";
import { isBack } from "./answer";
import { arrive, depart } from "./trip";

type Props = { name: string; onChallenge: (challenge: string) => void; onDone: () => Promise<void> };

// The button that leaves for the sign-in provider. Back from it, the sign-in ends here; an account with a
// second factor goes on to its step.
export default function SsoStart({ name, onChallenge, onDone }: Props) {
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(() => isBack("in."));
  const settle = (step: Promise<unknown>) => step.catch(setError).finally(() => setBusy(false));
  const start = () => {
    setError(null);
    setBusy(true);
    void settle(depart("in."));
  };
  const back = useEffectEvent(() => {
    const arrival = arrive("in.");
    if (arrival) void settle(arrival.then((asked) => (asked ? onChallenge(asked.challenge) : onDone())));
  });
  useEffect(() => back(), []);
  return (
    <>
      <Button variant="outline" type="button" disabled={busy} onClick={start}>
        {w(busy ? "in.busy" : "in.submit", { name })}
      </Button>
      <Problems error={error} />
    </>
  );
}
