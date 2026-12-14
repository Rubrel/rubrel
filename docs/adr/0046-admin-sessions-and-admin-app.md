# 0046. Admin sign-in with a token-backed session, and how the admin is built

- Status: Proposed
- Date: 2026-12-14
- Deciders: Olivier
- Target version: POC
- Refines: [0013](0013-permission-and-token-model.md) (session row), [0028](0028-admin-react-inertia-shadcn-ui-lucide-icons.md) (Inertia)

## Context

The POC needs an admin in which a collection is created and an article written. Sign-in by passkey or
password with 2FA (F-USR-02) is not built yet, and Valkey (ADR 0018), where ADR 0013 puts sessions, is
not wired either. The only credential that exists is the personal API token printed by
`rubrel admin <email>`.

## Decision

### Sign-in

- The user pastes a **personal** API token once. `POST /api/v1/session` exchanges it for a session.
  Agent and public read tokens are refused.
- The session is a 32-byte random secret in the `__Host-rubrel_session` cookie: `HttpOnly`, `Secure`,
  `SameSite=Strict`, `Path=/`. The token is never stored in the browser, and the server keeps only the
  SHA-256 of the secret, in the `sessions` table (migration 0005).
- A session is **bound to its token**. Each request checks the token again (revoked, expired, owner
  disabled, allowed networks) and computes the permissions from the owner's roles, narrowed by the
  token's restrictions. A restricted token therefore opens a restricted session, and a session cannot
  create tokens.
- It lasts 12 hours at most, never longer than its token, and ends after 2 hours without a request.
  Signing out deletes it.
- **CSRF**: besides `SameSite=Strict`, a request that changes something must repeat in `X-CSRF-Token`
  a value derived from the secret (HMAC), which only a page of this origin can read, and must not come
  from another origin (`net/http.CrossOriginProtection`). Sign-in itself requires this origin and a JSON
  body.
- **Rate limit**: 10 failed sign-ins per client (IPv4 address or IPv6 /64) per 15 minutes, then 429
  with `Retry-After`.
- **Audit**: `session.signIn`, `session.signOut` and `session.signInRefused`. A refused token has no
  actor, so the log gains the `anonymous` actor kind. Attempts past the limit are not logged, so that
  guessing cannot fill the append-only log.
- `/api/v1/session` is the admin's own route. It is not part of the public API described in OpenAPI,
  and may change.
- A request with an `Authorization` header ignores the cookie.

### Admin app and Inertia

Inertia (ADR 0028) is **not** used yet. The admin is a React single-page application on the same public
API as any other client:

- the POC criterion is that content entered in the admin is read through the API: using that API
  from the admin proves it on every screen;
- the demo must keep running with no server;
- Inertia needs a server adapter and a second data path per page, while Laravel Go routing (ADR 0001),
  which would host it, is not there.

To revisit when Laravel Go routing lands.

## Differences from ADR 0013

| ADR 0013 | Here | Why |
| --- | --- | --- |
| `SameSite=Lax` | `SameSite=Strict` | Nothing links into the admin with a state that needs the cookie |
| Session in Valkey | Session in PostgreSQL | Valkey is not wired yet; the store is behind an interface |
| Re-authentication before sensitive actions | Not yet | Comes with passkeys and 2FA (F-USR-02) |
| Progressive lockout per IP and per account | Fixed window per client | A token names no account; progressive lockout comes with accounts |

## Consequences

- The rate limit is held in memory, per server instance, and reads the connection's address. Behind a
  reverse proxy, every client shares the proxy's address until trusted forwarding headers exist.
- `Secure` cookies need HTTPS. Chrome and Firefox also accept them on `http://localhost` and
  `http://127.0.0.1`; Safari does not.
- Authentication, sessions and a migration are sensitive zones (AGENTS.md): human review required.
