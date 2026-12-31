import { lazy, Suspense } from "react";
import Passkeys from "./Passkeys";
import { Sessions } from "./Sessions";

const OtherWays = lazy(() => import("./OtherWays"));

export default function Credentials(props: { user: string; own: boolean }) {
  return (
    <>
      <Passkeys {...props} />
      <Suspense>
        <OtherWays {...props} />
      </Suspense>
      <Sessions {...props} />
    </>
  );
}
