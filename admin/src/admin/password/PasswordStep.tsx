import { Button } from "@/components/ui/button";
import { useState, type FormEvent } from "react";
import { request } from "../api";
import { Problems, TextField } from "../ui";
import { w } from "./password-words";

type Props = { onChallenge: (challenge: string) => void; onDone: () => Promise<void> };

// Signing in with a password, or choosing one with a sign-in or recovery code, which signs in too. An
// account with a second factor goes on to its step.
export default function PasswordStep({ onChallenge, onDone }: Props) {
  const [choosing, setChoosing] = useState(false);
  const [who, setWho] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    setBusy(true);
    const [path, name] = choosing ? ["/auth/password/reset", "code"] : ["/auth/password", "email"];
    request<{ challenge: string } | undefined>("POST", path, { [name]: who.trim(), password })
      .then((asked) => (asked ? onChallenge(asked.challenge) : onDone()))
      .catch(setError)
      .finally(() => setBusy(false));
  };
  const change = () => {
    setChoosing(!choosing);
    setWho("");
    setPassword("");
    setError(null);
  };
  return (
    <form onSubmit={submit} className="flex w-full max-w-md flex-col items-start gap-4 [&>div]:w-full">
      <TextField
        key={String(choosing)}
        label={w(choosing ? "in.code" : "in.email")}
        help={choosing ? w("in.forgot.help") : undefined}
        type={choosing ? "text" : "email"}
        autoComplete={choosing ? "off" : "username"}
        required
        autoFocus
        value={who}
        onValue={setWho}
      />
      <TextField
        label={w(choosing ? "new.password" : "in.password")}
        help={choosing ? w("new.help") : undefined}
        type="password"
        autoComplete={choosing ? "new-password" : "current-password"}
        minLength={choosing ? 12 : undefined}
        required
        value={password}
        onValue={setPassword}
      />
      <Problems error={error} />
      <Button type="submit" className="w-full" disabled={busy}>
        {w(choosing ? "own.set" : "in.submit")}
      </Button>
      <Button variant="outline" type="button" onClick={change}>
        {w(choosing ? "in.known" : "in.forgot")}
      </Button>
    </form>
  );
}
