import { lazy, Suspense } from "react";
import Passkeys from "./Passkeys";
import { Sessions } from "./Sessions";

const SecondFactor = lazy(() => import("../factor/SecondFactor"));

export default function Credentials(props: { user: string; own: boolean }) {
  return (
    <>
      <Passkeys {...props} />
      <Suspense fallback={null}>
        <SecondFactor {...props} />
      </Suspense>
      <Sessions {...props} />
    </>
  );
}
