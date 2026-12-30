import { Button } from "@/components/ui/button";
import { lazy, useEffect, useState } from "react";
import { m } from "./access/messages";
import { methods, signInWithPasskey, supported } from "./access/passkey";
import { Problems } from "./ui";
import "./access/access.css";

const CodeStep = lazy(() => import("./factor/CodeStep"));

const PasswordStep = lazy(() => import("./password/PasswordStep"));

// onDone reads the session just opened and enters the admin.
type Props = { onDone: () => Promise<void> };

// The other ways in (ADR 0052, ADR 0097): a passkey, a password, or a code; and the second step of a sign-in
// (ADR 0096).
export default function SignInMore(
  props: Props & { challenge: string; onChallenge: (challenge: string) => void },
) {
  const [way, setWay] = useState("");
  const [offered, setOffered] = useState({ passkeys: false, passwords: false });
  const [error, setError] = useState<unknown>(null);
  // Without an answer there is no button: the token still signs in.
  useEffect(() => void methods().then(setOffered, () => undefined), []);
  if (props.challenge) return <CodeStep {...props} />;
  const signIn = () => {
    setError(null);
    signInWithPasskey().then(props.onDone).catch(setError);
  };
  const other = (name: "password" | "code") => (
    <Button variant="outline" type="button" onClick={() => setWay(name)}>
      {m(`signIn.${name}`)}
    </Button>
  );
  return (
    <>
      {offered.passkeys && supported() && (
        <Button variant="outline" type="button" onClick={signIn}>
          {m("signIn.passkey")}
        </Button>
      )}
      <Problems error={error} />
      {way === "password" ? <PasswordStep {...props} /> : offered.passwords && other("password")}
      {way === "code" ? <CodeStep {...props} /> : other("code")}
    </>
  );
}
