import { lazy, Suspense } from "react";
import Passkeys from "./Passkeys";
import { Sessions } from "./Sessions";

const Factors = lazy(() => import("../factor/Factors"));

export default function Credentials(props: { user: string; own: boolean }) {
  return (
    <>
      <Passkeys {...props} />
      <Suspense fallback={null}>
        <Factors {...props} />
      </Suspense>
      <Sessions {...props} />
    </>
  );
}
