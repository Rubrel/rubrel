import { format, type Values } from "../../i18n";

// Passwords (F-USR-02, ADR 0097): a catalog of its own, loaded where a site uses them. English by default
// (ADR 0036).
const en = {
  "in.email": "Email",
  "in.password": "Password",
  "in.submit": "Sign in with the password",
  "in.forgot": "Choose a password with a code",
  "in.forgot.help": "An administrator gives you a sign-in code. A recovery code works too.",
  "in.code": "Sign-in or recovery code",
  "in.known": "I know my password",
  "new.password": "New password",
  "new.help": "12 characters or more. A few words together are easy to remember and hard to guess.",
  "own.title": "Password",
  "own.since": "Set {date}.",
  "own.none": "No password.",
  "own.off": "This site does not use passwords.",
  "own.set": "Set the password",
  "own.set.help": "Your other sessions end.",
  "own.saved": "Password set.",
  "own.remove": "Remove the password",
  "own.remove.confirm": "Remove the password? The sessions it opened end.",
};

export const w = (key: keyof typeof en, values?: Values) => format(en[key], values);
