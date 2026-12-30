import { Button } from "@/components/ui/button";
import { useEffect, useState, type FormEvent } from "react";
import { m } from "../access/messages";
import { enabled, signInWithPasskey } from "../access/passkey";
import { SecretDialog } from "../access/Secret";
import { request } from "../api";
import { Problems, TextField } from "../ui";
import { w } from "./factor-words";

type Props = {
  challenge: string;
  onChallenge: (challenge: string) => void;
  onDone: () => Promise<void>;
};

// A code typed to sign in: a sign-in or recovery code, or the second step once a challenge is open.
export default function CodeStep(props: Props) {
  return props.challenge ? <SecondStep {...props} /> : <RedeemCode {...props} />;
}

// The second step of a sign-in without a passkey. A challenge takes a few codes and a few minutes; after
// that every code is refused and one starts again.
function SecondStep({ challenge, onChallenge, onDone }: Props) {
  const [code, setCode] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [passkeys, setPasskeys] = useState(false);
  useEffect(() => void enabled().then(setPasskeys, () => setPasskeys(false)), []);
  const run = (step: Promise<unknown>) => {
    setError(null);
    setBusy(true);
    step
      .then(onDone)
      .catch(setError)
      .finally(() => setBusy(false));
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    run(request("POST", "/auth/second-factor", { challenge, code }));
  };
  return (
    <form onSubmit={submit} className="flex w-full max-w-md flex-col items-start gap-4 [&>div]:w-full">
      <TextField
        label={w("step.code")}
        help={w("step.help")}
        autoComplete="one-time-code"
        spellCheck={false}
        required
        autoFocus
        value={code}
        onValue={setCode}
      />
      <Problems error={error} />
      <Button type="submit" className="w-full" disabled={busy}>
        {w("step.submit")}
      </Button>
      <div className="flex flex-wrap gap-2">
        {passkeys && (
          <Button variant="outline" type="button" onClick={() => run(signInWithPasskey())}>
            {w("step.passkey")}
          </Button>
        )}
        <Button variant="outline" type="button" onClick={() => onChallenge("")}>
          {w("step.restart")}
        </Button>
      </div>
    </form>
  );
}

// Signing in with a sign-in or recovery code: it is exchanged for a token, shown once to
// be kept, which opens the session.
function RedeemCode({ onDone, onChallenge }: Props) {
  const [code, setCode] = useState("");
  const [result, setResult] = useState<{ token: string; challenge?: string } | null>(null);
  const [error, setError] = useState<unknown>(null);
  const redeem = async () => {
    const { token } = await request<{ token: string }>("POST", "/auth/invitation", { code: code.trim() });
    const asked = await request<{ challenge: string } | undefined>("POST", "/session", { token });
    setResult({ token, ...asked });
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    redeem().catch(setError);
  };
  return (
    <>
      <form
        onSubmit={submit}
        className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
      >
        <TextField
          label={m("code.label")}
          type="password"
          autoComplete="off"
          required
          autoFocus
          value={code}
          onValue={setCode}
        />
        <Problems error={error} />
        <Button type="submit">{m("code.submit")}</Button>
      </form>
      {result && (
        <SecretDialog
          title={m("tokens.secret.title")}
          help={m("code.keep")}
          value={result.token}
          onClose={() => {
            setResult(null);
            if (result.challenge) onChallenge(result.challenge);
            else onDone().catch(setError);
          }}
        />
      )}
    </>
  );
}
