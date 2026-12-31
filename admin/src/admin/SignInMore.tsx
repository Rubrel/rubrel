import { Button } from "@/components/ui/button";
import { lazy, Suspense, useEffect, useState } from "react";
import { m } from "./access/messages";
import { methods, signInWithPasskey } from "./access/passkey";
import { Problems } from "./ui";
import "./access/access.css";

const SignInWay = lazy(() => import("./SignInWay"));

// onDone reads the session just opened and enters the admin.
type Props = { onDone: () => Promise<void> };

// The other ways in (ADR 0052, ADR 0097): a passkey, the provider of the site, a password, or a code; and the second step of a sign-in
// (ADR 0096).
export default function SignInMore(
  props: Props & { challenge: string; onChallenge: (challenge: string) => void },
) {
  const [way, setWay] = useState("");
  const [offered, setOffered] = useState({ passkeys: false, passwords: false, sso: "" });
  const [error, setError] = useState<unknown>(null);
  // Without an answer there is no button: the token still signs in.
  useEffect(() => void methods().then(setOffered, () => undefined), []);
  const step = (name: string) => (
    <Suspense fallback={null}>
      <SignInWay {...props} way={name} name={offered.sso} />
    </Suspense>
  );
  if (props.challenge) return step("code");
  const signIn = () => {
    setError(null);
    signInWithPasskey().then(props.onDone).catch(setError);
  };
  const other = (name: "passkey" | "password" | "code", choose = () => setWay(name)) => (
    <Button variant="outline" type="button" onClick={choose}>
      {m(`signIn.${name}`)}
    </Button>
  );
  return (
    <>
      {offered.passkeys && other("passkey", signIn)}
      {offered.sso && step("sso")}
      <Problems error={error} />
      {way === "password" ? step("password") : offered.passwords && other("password")}
      {way === "code" ? step("code") : other("code")}
    </>
  );
}
