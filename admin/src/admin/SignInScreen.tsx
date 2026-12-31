import { Card, CardContent, CardHeader } from "@/components/ui/card";
import type { Session } from "./api";
import { m } from "./messages";
import { SignInForm } from "./SignIn";
import { Heading } from "./ui";

// The screen of whoever is signed out: a chunk of its own, that nobody fetches once signed in.
export default function SignInScreen({ onSignedIn }: { onSignedIn: (session: Session) => void }) {
  return (
    <main className="admin-sign-in">
      <p className="admin-brand">
        <strong>rubrel</strong>
        {m("signIn.tagline")}
      </p>
      <Card>
        <CardHeader>
          <p className="admin-lettrine" aria-hidden="true">
            R
          </p>
          <Heading>{m("signIn.title")}</Heading>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <SignInForm onSignedIn={onSignedIn} />
        </CardContent>
      </Card>
    </main>
  );
}
