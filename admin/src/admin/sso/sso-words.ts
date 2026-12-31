import { format, type Values } from "../../i18n";

// Single sign-on (F-USR-02, ADR 0097): a catalog of its own, loaded where a provider is configured. English
// by default (ADR 0036).
const en = {
  "in.submit": "Sign in with {name}",
  "in.busy": "Signing in with {name}",
  "back.cancelled": "The sign-in service did not let you in, or you cancelled.",
  "back.lost": "This answer of the sign-in service is not for this tab, or it was used already. Start again.",
  "own.title": "Single sign-on",
  "own.help":
    "Your account here is linked to the one you sign in with at your organization. If Rubrel asks you to confirm your identity and you have no passkey, sign out and in again.",
  "own.none": "Not linked. Link your account to sign in with {name}.",
  "own.link": "Link with {name}",
  "own.nameless": "Account without an email",
  "own.used": "{host}, last used {date}",
  "own.unused": "{host}, never used",
  "own.unlink": "Unlink",
  "own.unlink.label": "Unlink {name}",
  "own.unlink.confirm":
    "Unlink {name}? It no longer signs in here, and the sessions it opened end. If you signed in with it, you are signed out.",
};

export const w = (key: keyof typeof en, values?: Values) => format(en[key], values);
