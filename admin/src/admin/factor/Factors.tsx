import { PasswordSection } from "../password/PasswordSection";
import SecondFactor from "./SecondFactor";

// What an account signs in with besides passkeys and tokens: a chunk of its own.
export default function Factors(props: { user: string; own: boolean }) {
  return (
    <>
      <SecondFactor {...props} />
      <PasswordSection {...props} />
    </>
  );
}
