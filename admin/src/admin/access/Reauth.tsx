import { useState } from "react";
import { ApiError } from "../api";
import { Problems } from "../ui";
import { ReauthDialog } from "./ReauthDialog";

type Action = () => Promise<unknown>;

// Runs the writes of a screen: their errors, and the confirmation of identity when one is asked for.
export function useAction() {
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [waiting, setWaiting] = useState<Action | null>(null);
  const run = (action: Action) => {
    setError(null);
    setBusy(true);
    action()
      .catch((failure) => {
        if (failure instanceof ApiError && failure.reauth) setWaiting(() => action);
        else setError(failure);
      })
      .finally(() => setBusy(false));
  };
  const feedback = (
    <>
      <Problems error={error} />
      {waiting && (
        <ReauthDialog
          onConfirmed={() => {
            setWaiting(null);
            run(waiting);
          }}
          onCancel={() => setWaiting(null)}
        />
      )}
    </>
  );
  return { run, busy, feedback };
}
