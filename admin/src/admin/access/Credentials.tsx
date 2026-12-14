import Passkeys from "./Passkeys";
import { Sessions } from "./Sessions";

export default function Credentials(props: { user: string; own: boolean }) {
  return (
    <>
      <Passkeys {...props} />
      <Sessions {...props} />
    </>
  );
}
