import { request } from "../api";

// The browser's side of the WebAuthn ceremonies (ADR 0052): the server's options go to the
// authenticator, its answer goes back.

type Challenge<T> = { ceremony: string; options: T };

export const supported = () =>
  typeof PublicKeyCredential !== "undefined" && "parseRequestOptionsFromJSON" in PublicKeyCredential;

// Whether this site has passkeys, and this browser can use them.
export const enabled = () =>
  request<{ passkeys: boolean }>("POST", "/auth/methods", {}).then((b) => b.passkeys && supported());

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
