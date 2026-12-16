import { Button } from "@/components/ui/button";
import { lazy, Suspense, useState, type FormEvent } from "react";
import { ApiError, request, type Session } from "./api";
import { m, type AdminKey } from "./messages";
import { TextField } from "./ui";

const SignInMore = lazy(() => import("./SignInMore"));

const FAILURES: Record<number, AdminKey> = { 401: "signIn.refused", 429: "signIn.limited" };

// Exchanges the token for a session, then reads it back: a browser that refused the Secure cookie
// (plain HTTP away from localhost) would otherwise fail on the next request with no explanation.
async function signIn(token: string): Promise<Session> {
  await request("POST", "/session", { token });
  return request<Session>("GET", "/session").catch((error) => {
    throw error instanceof ApiError && error.status === 401 ? new Error(m("signIn.cookie")) : error;
  });
}

function failureOf(error: unknown): string {
  if (error instanceof ApiError) {
    const known = FAILURES[error.status];
    return known ? m(known) : error.message;
  }
  return error instanceof Error && error.message === m("signIn.cookie")
    ? error.message
    : m("session.unreachable");
}

type Props = { onSignedIn: (session: Session) => void };

export function SignInForm({ onSignedIn }: Props) {
  return (
    <>
      <TokenSignIn onSignedIn={onSignedIn} />
      <Suspense fallback={null}>
        <SignInMore onSignedIn={onSignedIn} />
      </Suspense>
    </>
  );
}

function TokenSignIn({ onSignedIn }: Props) {
  const [token, setToken] = useState("");
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setFailure("");
    signIn(token.trim()).then(
      (session) => {
        setToken("");
        setBusy(false);
        onSignedIn(session);
      },
      (error) => {
        setBusy(false);
        setFailure(failureOf(error));
      },
    );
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
