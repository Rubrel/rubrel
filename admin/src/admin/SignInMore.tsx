import { Button } from "@/components/ui/button";
import { useEffect, useState, type FormEvent } from "react";
import { request, type Session } from "./api";
import { m } from "./access/messages";
import { enabled, signInWithPasskey } from "./access/passkey";
import { SecretDialog } from "./access/Secret";
import { Problems, TextField } from "./ui";
import "./access/access.css";

type Props = { onSignedIn: (session: Session) => void };

const session = () => request<Session>("GET", "/session");

function Passkey({ onSignedIn }: Props) {
  const [offered, setOffered] = useState(false);
  const [error, setError] = useState<unknown>(null);
  // Without an answer there is no button: the token still signs in.
  useEffect(() => void enabled().then(setOffered, () => setOffered(false)), []);
  if (!offered) return null;
  const signIn = () => {
    setError(null);
    signInWithPasskey().then(session).then(onSignedIn, setError);
  };
  return (
    <>
      <Button variant="outline" type="button" onClick={signIn}>
        {m("signIn.passkey")}
      </Button>
      <Problems error={error} />
    </>
  );
}

// The other ways in (ADR 0052): a passkey, or a code.
export default function SignInMore({ onSignedIn }: Props) {
  const [withCode, setWithCode] = useState(false);
  return (
    <>
      <Passkey onSignedIn={onSignedIn} />
      {withCode ? (
        <RedeemCode onSignedIn={onSignedIn} />
      ) : (
        <Button variant="outline" type="button" onClick={() => setWithCode(true)}>
          {m("signIn.code")}
        </Button>
      )}
    </>
  );
}

// Signing in with a sign-in or recovery code: it is exchanged for a token, shown once to
// be kept, which opens the session.
function RedeemCode({ onSignedIn }: Props) {
  const [code, setCode] = useState("");
  const [result, setResult] = useState<{ token: string; session: Session } | null>(null);
  const [error, setError] = useState<unknown>(null);
  const redeem = async () => {
    const { token } = await request<{ token: string }>("POST", "/auth/invitation", { code: code.trim() });
    await request("POST", "/session", { token });
    setResult({ token, session: await session() });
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
          onClose={() => onSignedIn(result.session)}
        />
      )}
    </>
  );
}
