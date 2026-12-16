import { lazy, Suspense } from "react";

// What signs a person in, passkeys and sessions: a chunk of its own under an account.
const Credentials = lazy(() => import("./Credentials"));

export function SignInCredentials(props: { user: string; own: boolean }) {
  return (
    <Suspense fallback={null}>
      <Credentials {...props} />
    </Suspense>
  );
}
