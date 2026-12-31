import { format, type Values } from "../../i18n";

// The second factor (F-USR-02, ADR 0096): a catalog of its own, loaded with the parts that ask for it or
// change it. English by default (ADR 0036).
const en = {
  "step.help":
    "Your account asks for a second step: the code your authenticator app shows, or a recovery code.",
  "step.code": "Authenticator or recovery code",
  "step.submit": "Continue",
  "step.passkey": "Use a passkey instead",
  "step.restart": "Start again",
  "due.title": "Protect your account",
  "due.help":
    "Your role needs a second factor: something besides your token. Add one to carry on. A passkey is the safest: it cannot be phished, and signs you in on its own.",
  "due.signOut": "Sign out",
  "app.title": "Authenticator app",
  "app.since": "Added {date}. It is asked for each time you sign in without a passkey.",
  "app.since.other": "Added {date}.",
  "app.none": "No authenticator app.",
  "app.required": "Your role needs a second factor.",
  "app.add": "Add an authenticator app",
  "app.replace": "Replace the app",
  "app.remove": "Remove the app",
  "app.remove.confirm": "Remove the authenticator app? A token alone will sign you in again.",
  "app.remove.other": "Remove the authenticator app of this account? Their sessions end.",
  "app.scan": "Scan this code with your authenticator app, then type the six digits it shows.",
  "app.qr": "QR code for your authenticator app. The key below does the same.",
  "app.key": "Or type this key in the app",
  "app.code": "Six-digit code",
  "app.confirm": "Turn on",
  "codes.left": "Recovery codes left: {count}",
  "codes.title": "Recovery codes",
  "codes.help":
    "Keep them somewhere safe: each stands in once for your passkey or authenticator app. They are not shown again.",
  "codes.renew": "New recovery codes",
  "role.label": "Second factor",
  "role.help": "Asked for when someone with this role signs in without a passkey.",
  "role.default.on": "Follow the default: required",
  "role.default.off": "Follow the default: optional",
  "role.default": "Follow the default",
  "role.on": "Required",
  "role.off": "Optional",
  "role.save": "Save the requirement",
  "role.saved": "Saved.",
};

export const w = (key: keyof typeof en, values?: Values) => format(en[key], values);
