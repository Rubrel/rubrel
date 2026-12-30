import { Button } from "@/components/ui/button";
import { lazy, useEffect, useState } from "react";
import { m } from "./access/messages";
import { enabled, signInWithPasskey } from "./access/passkey";
import { Problems } from "./ui";
import "./access/access.css";

const CodeStep = lazy(() => import("./factor/CodeStep"));

// onDone reads the session just opened and enters the admin.
type Props = { onDone: () => Promise<void> };

function Passkey({ onDone }: Props) {
  const [offered, setOffered] = useState(false);
  const [error, setError] = useState<unknown>(null);
  // Without an answer there is no button: the token still signs in.
  useEffect(() => void enabled().then(setOffered, () => setOffered(false)), []);
  if (!offered) return null;
  const signIn = () => {
    setError(null);
    signInWithPasskey().then(onDone).catch(setError);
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

// The other ways in (ADR 0052): a passkey, or a code; and the second step of a sign-in (ADR 0096).
export default function SignInMore(
  props: Props & { challenge: string; onChallenge: (challenge: string) => void },
) {
  const [withCode, setWithCode] = useState(false);
  return (
    <>
      {!props.challenge && <Passkey onDone={props.onDone} />}
      {props.challenge || withCode ? (
        <CodeStep {...props} />
      ) : (
        <Button variant="outline" type="button" onClick={() => setWithCode(true)}>
          {m("signIn.code")}
        </Button>
      )}
    </>
  );
}
