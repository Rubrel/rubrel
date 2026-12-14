import { useState, type FormEvent } from "react";
import { request, type Session } from "./api";
import { m } from "./access/messages";
import { SecretDialog } from "./access/Secret";
import { Problems, TextField } from "./ui";
import "./access/access.css";

// Signing in with a code from an administrator (ADR 0052): it is exchanged for a token, shown once to
// be kept, which opens the session.
export default function RedeemCode({ onSignedIn }: { onSignedIn: (session: Session) => void }) {
  const [code, setCode] = useState("");
  const [result, setResult] = useState<{ token: string; session: Session } | null>(null);
  const [error, setError] = useState<unknown>(null);
  const redeem = async () => {
    const { token } = await request<{ token: string }>("POST", "/auth/invitation", { code: code.trim() });
    await request("POST", "/session", { token });
    setResult({ token, session: await request<Session>("GET", "/session") });
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    redeem().catch(setError);
  };
  return (
    <>
      <form onSubmit={submit} className="admin-form">
        <TextField
          label={m("users.code.title")}
          type="password"
          autoComplete="off"
          required
          autoFocus
          value={code}
          onValue={setCode}
        />
        <Problems error={error} />
        <button type="submit" className="admin-button admin-primary">
          {m("code.submit")}
        </button>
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
