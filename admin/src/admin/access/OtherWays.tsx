import { lazy, Suspense } from "react";

const Factors = lazy(() => import("../factor/Factors"));
const SsoSection = lazy(() => import("../sso/SsoSection"));

// What an account signs in with besides passkeys and tokens: a router, as the names of the chunks weigh more
// than its code.
export default function OtherWays(props: { user: string; own: boolean }) {
  return (
    <>
      <Suspense fallback={null}>
        <Factors {...props} />
      </Suspense>
      <Suspense fallback={null}>
        <SsoSection {...props} />
      </Suspense>
    </>
  );
}
