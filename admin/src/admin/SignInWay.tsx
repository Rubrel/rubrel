import { lazy } from "react";

const CodeStep = lazy(() => import("./factor/CodeStep"));
const PasswordStep = lazy(() => import("./password/PasswordStep"));
const SsoStart = lazy(() => import("./sso/SsoStart"));

type Props = {
  way: string;
  name: string;
  challenge: string;
  onChallenge: (challenge: string) => void;
  onDone: () => Promise<void>;
};

// One way in, each a chunk of its own: a router, as the names of the chunks weigh more than its code.
export default function SignInWay({ way, ...props }: Props) {
  if (way === "sso") return <SsoStart {...props} />;
  return way === "password" ? <PasswordStep {...props} /> : <CodeStep {...props} />;
}
