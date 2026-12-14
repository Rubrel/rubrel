import { lazy, Suspense, useState, type FormEvent } from "react";
import { ApiError, request, type Session } from "./api";
import { m, type AdminKey } from "./messages";
import { TextField } from "./ui";

const RedeemCode = lazy(() => import("./RedeemCode"));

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
  const [withCode, setWithCode] = useState(false);
  return (
    <>
      <TokenSignIn onSignedIn={onSignedIn} />
      {withCode ? (
        <Suspense fallback={null}>
          <RedeemCode onSignedIn={onSignedIn} />
        </Suspense>
      ) : (
        <button type="button" className="admin-button" onClick={() => setWithCode(true)}>
          {m("signIn.code")}
        </button>
      )}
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
    <form onSubmit={submit} className="admin-form">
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
        <p role="alert" className="admin-problem">
          {failure}
        </p>
      )}
      <button type="submit" className="admin-button admin-primary" disabled={busy}>
        {m("signIn.submit")}
      </button>
    </form>
  );
}
