import { Button } from "@/components/ui/button";
import { lazy, Suspense, useState, type FormEvent } from "react";
import { ApiError, request, type Session } from "./api";
import { m, type AdminKey } from "./messages";
import { TextField } from "./ui";

const SignInMore = lazy(() => import("./SignInMore"));

const FAILURES: Record<number, AdminKey> = { 401: "signIn.refused", 429: "signIn.limited" };

// Reads the session just opened: a browser that refused the Secure cookie (plain HTTP away from localhost)
// would otherwise fail on the next request with no explanation.
const opened = () =>
  request<Session>("GET", "/session").catch((error) => {
    throw error instanceof ApiError && error.status === 401 ? new ApiError(0, m("signIn.cookie")) : error;
  });

function failureOf(error: unknown): string {
  if (!(error instanceof ApiError)) return m("session.unreachable");
  const known = FAILURES[error.status];
  return known ? m(known) : error.message;
}

type Props = { onSignedIn: (session: Session) => void };

// A token, or another way in; then, for an account with a second factor, a code (ADR 0096).
export function SignInForm({ onSignedIn }: Props) {
  const [challenge, setChallenge] = useState("");
  const finish = () => opened().then(onSignedIn);
  return (
    <>
      {!challenge && <TokenSignIn onChallenge={setChallenge} onDone={finish} />}
      <Suspense fallback={null}>
        <SignInMore challenge={challenge} onChallenge={setChallenge} onDone={finish} />
      </Suspense>
    </>
  );
}

type Next = { onChallenge: (challenge: string) => void; onDone: () => Promise<void> };

function TokenSignIn({ onChallenge, onDone }: Next) {
  const [token, setToken] = useState("");
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setFailure("");
    request<{ challenge: string } | undefined>("POST", "/session", { token: token.trim() })
      .then((asked) => (asked?.challenge ? onChallenge(asked.challenge) : onDone()))
      .catch((error) => setFailure(failureOf(error)))
      .finally(() => setBusy(false));
  };
  return (
    <form
      onSubmit={submit}
      className="flex w-full max-w-md flex-col items-start gap-4 *:data-[slot=field]:w-full [&>div]:w-full"
    >
      <TextField
        label={m("signIn.token")}
        help={m("signIn.help")}
        type="password"
        autoComplete="off"
        spellCheck={false}
        required
        value={token}
        onValue={setToken}
      />
      {failure && (
        <p role="alert" className="text-sm text-destructive">
          {failure}
        </p>
      )}
      <Button type="submit" className="w-full" disabled={busy}>
        {m("signIn.submit")}
      </Button>
    </form>
  );
}
