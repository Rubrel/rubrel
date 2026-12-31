import { request } from "../api";

// The browser's side of the WebAuthn ceremonies (ADR 0052): the server's options go to the
// authenticator, its answer goes back.

type Challenge<T> = { ceremony: string; options: T };

const supported = () =>
  typeof PublicKeyCredential !== "undefined" && "parseRequestOptionsFromJSON" in PublicKeyCredential;

type Methods = { passkeys: boolean; passwords: boolean; sso: string };

// The ways to sign in to this site with this browser; `sso` is the name of its sign-in provider, empty
// without one.
export const methods = () =>
  request<Methods>("POST", "/auth/methods", {}).then((b) => ({ ...b, passkeys: b.passkeys && supported() }));

// Whether this site has passkeys, and this browser can use them.
export const enabled = () => methods().then((b) => b.passkeys);

async function assert(path: string) {
  const { ceremony, options } = await request<Challenge<PublicKeyCredentialRequestOptionsJSON>>(
    "POST",
    `${path}/options`,
    {},
  );
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options);
  const made = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential;
  await request("POST", path, { ceremony, credential: made.toJSON() });
}

export const signInWithPasskey = () => assert("/auth/passkey");

export const confirmWithPasskey = () => assert("/admin/reauth/passkey");

// Confirms with what was typed: a code of an authenticator app or a recovery code, a token, or the password
// of the account where the site has them.
export function confirmWith(typed: string, passwords: boolean) {
  const given = typed.trim();
  const [path, body] = /^(\d{3} ?\d{3}|rbi_.*)$/.test(given)
    ? ["/code", { code: given }]
    : passwords && !given.startsWith("rbl_")
      ? ["/password", { password: typed }]
      : ["", { token: given }];
  return request("POST", `/admin/reauth${path}`, body);
}

// Adds a passkey; the first one comes with recovery codes.
export async function addPasskey(name: string) {
  const { ceremony, options } = await request<Challenge<PublicKeyCredentialCreationOptionsJSON>>(
    "POST",
    "/admin/passkeys/options",
    {},
  );
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options);
  const made = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential;
  const credential = made.toJSON();
  return request<{ recovery_codes: string[] }>("POST", "/admin/passkeys", { ceremony, name, credential });
}
