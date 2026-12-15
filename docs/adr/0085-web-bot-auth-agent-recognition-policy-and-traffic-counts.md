# 0085. Web Bot Auth: agent recognition, per-agent policy and traffic counts

- Status: Proposed
- Date: 2026-12-15
- Deciders: Olivier
- Target version: v1.0
- Source: `docs/ROADMAP-STATUS.md` (lane S), F-SEO-03, `docs/specs/Vision-and-functional.md`
- Refines: [0023](0023-agent-traffic-web-bot-auth-and-per-agent-policy.md), [0051](0051-public-site-for-search-engines-and-agents.md), [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md)

## Context

ADR 0023 decided to recognize the AI agents that visit a site and let the administrator govern them, and left the how
open. A User-Agent header proves nothing: anyone can send "GPTBot". The Web Bot Auth drafts give agents a way to prove
who they are: each request is signed (RFC 9421 HTTP Message Signatures), and the agent names the directory of its keys
in a `Signature-Agent` field.

This ADR is **sensitive** (AGENTS.md, "authentication", "sending data outside"): it verifies signatures sent by
strangers, and makes the server fetch an address a stranger names.

Specification followed, read on 2026-12-15 (all are expired individual drafts, replaced by IETF working group drafts
with the same content, which is why the names below are recorded exactly):

- `draft-meunier-webbotauth-httpsig-protocol-02` (signature parameters, `Signature-Agent`, what a verifier must do),
  with `draft-meunier-web-bot-auth-architecture-05`;
- `draft-meunier-http-message-signatures-directory-05` (the key directory, its well-known path and media type);
- RFC 9421 (HTTP Message Signatures), RFC 8941 (Structured Field Values), RFC 7638 and RFC 8037 (JWK thumbprints).

## Decision

### The principle: a claim never earns a favor

A request is **verified**, **claimed** or **human**. Only a verified agent is treated by identity. Everything a request
says about itself (its User-Agent, a signature that does not verify) leaves it anonymous, with one exception that
makes the design safe: a **restriction** may rest on a claim, because lying about one's name only hurts the liar.

- A verified agent is served exactly as the anonymous public is. The policy "allow" means that, nothing more: it
  does not skip another limit (the search limiter keeps counting by address), and it never reaches what anonymous
  visitors cannot (drafts, the API, the admin: the guard stands in front of the public site's handler and nothing else).
- "Limit" and "block" apply to a verified agent by the origin of its directory, and to anyone whose User-Agent names
  the product token the administrator gave (a claim; the request is restricted, never favored). The two combine for a
  verified agent that also says a name: the stricter wins, so a block of "GPTBot" holds for the agent that signs as
  well as the one that does not, as robots.txt tells them. The token is matched as a whole word, without regard to
  case; the tokens every browser carries ("Mozilla", "Safari"...) are refused as rules.
- A rule "allow" for a token does nothing for a request that only claims the token.

### Verification (`core/botauth`)

- The signature is the one tagged `tag="web-bot-auth"` (only the first is tried, so nobody can make the server verify
  many). Required: `created`, `expires`, `keyid`, a `nonce`; covered: `@authority` or `@target-uri`, and the
  `Signature-Agent` member of the signature's label, covered as `"signature-agent";key="<label>"`. The legacy form
  (a single string, covered as `"signature-agent"`) is accepted; `type` other than `directory` (`jwks_uri`, `cimd`)
  is ignored, so such a request is unverified.
- Algorithm: **Ed25519** only. RSA-PSS is not implemented; a signature with another `alg` is unverified. Keys of
  other types are skipped in the directory.
- The signature base is built as RFC 9421 section 2.5 says, from the request the site sees: `@method`, `@authority`,
  `@scheme`, `@path`, `@query`, `@request-target`, `@target-uri` and plain or dictionary-member header fields. The
  authority and scheme are **the site's own, from `RUBREL_SITE_URL`**, never the request's Host, so a signature made for
  another site does not verify here. Without a public address nothing is verified (the log still counts claims, and
  token restrictions still apply). A test checks the base and signature of the RFC 9421 appendix B.2.6 Ed25519 example.
- Time: `created` may be 60 seconds ahead of the server, `expires` 60 seconds behind; `expires - created` is at most
  24 hours (the drafts' recommendation).
- **Nonce required**: a signature without one is unverified. The drafts leave it to the verifier; a signature that can be
  sent twice proves nothing the second time. Nonces of verified signatures are kept until the signature expires, per
  agent (5,000) and in all (100,000). A full cache fails closed (the request is unverified). **The cache is per
  instance**: behind several instances a replay to another instance is not seen; a shared store (Valkey, ADR 0018) is
  the answer when that matters.
- The `keyid` is compared, in constant time, with the thumbprint (RFC 7638/8037) computed from each key of the
  directory; the directory's own `kid` is never trusted. `nbf` and `exp` of a key are honored. The public key of RFC 9421's
  examples is refused (anybody holds its private half).
- The agent's identity is the **origin** of its directory (`https` only: a `data:` directory has no origin to bind an
  identity to). Keys are looked up by (origin, thumbprint), never by thumbprint alone.

### Fetching key directories

- Only through `core/outbound` (ADR 0077) with a new policy, `outbound.KeyDirectories`: HTTPS only, no redirect, 3
  seconds, 64 KiB. The operator's rules for internal addresses apply as everywhere. **A site whose operator limits
  outgoing hosts (`RUBREL_OUTBOUND_HOSTS`) can verify only the agents on that list.**
- The address is a stranger's choice, so everything is bounded: one fetch per origin at a time, at most four at once and
  thirty a minute for the server, 256 origins kept (the oldest read is forgotten first), at most 50 keys per directory.
  An answer is kept for its `max-age` between 5 minutes and 24 hours (an hour by default); a **failure is kept 5
  minutes** (the drafts' limit); a directory that lacks a key is read again at most once a minute (rotation).
- A request waits at most 2 seconds for a directory it does not know; the fetch goes on in the background and the next
  request finds it. A request that cannot wait is unverified, which is anonymous: never worse than not signing.
- The directory's own signature (`tag="http-message-signatures-directory"`) is **not checked**: the trust is in TLS to the
  origin the agent named, as the drafts allow ("SHOULD"). Left for a later change if an agent publishes through a
  third party.

### Policy and rules

Rules (`agent_rules`) name an agent by the origin of its directory, by a User-Agent token, or both, and give it a policy:
allow, limit (1 to 6,000 requests a minute) or block. Defaults (`agent_settings`) say what a verified agent without a
rule gets (allow by default) and the retention. Block answers 403 and limit answers 429 with `Retry-After`, both
`no-store`. `/robots.txt` is always served. Limits are in memory, per instance (a token bucket per origin or token).

`robots.txt` names every blocked token (`User-agent: GPTBot` / `Disallow: /`); the file is purged from the page cache
whenever a rule changes. `llms.txt` is a page like the others: a blocked agent gets 403 there too. An agent known only by
its origin cannot be named in robots.txt, which has no way to say so.

### Visits log

Privacy first: **a visit is never stored.** The log (`agent_traffic`) holds counts per hour, agent, class, outcome and
reason: no address, no User-Agent, no path, no query. The agent is the verified origin, or a product token from the
rules or from a short list of known bots; anything else is counted without a name. Counts are held in memory (2,000
kinds at most; the rest is counted as "other") and written every 10 seconds, so no request waits for the database. They
are kept 30 days by default (1 to 365, the administrator's choice) and pruned hourly and at start. Visitors with no
signature and no bot name are counted as one number per hour.

### Administration

Routes under `/api/v1/admin/agent-traffic`, served to signed-in people only (a token is refused), gated by
`settings.manage`, the permission of the "Search and agents" screen, which tokens can never hold. No new permission or
resource is added. Every change is in the audit log in the same transaction, a refusal too. The screen is a lazy section
of "Search and agents" (visits by agent and outcome with the reason a claim failed, the policies, the defaults).

## Consequences

- Migration 0019 adds `agent_rules`, `agent_settings` and `agent_traffic`.
- A verified agent gets nothing an anonymous visitor does not; a blocked or limited agent that signs honestly is told
  so. An agent that is not honest only stays anonymous: the policy by origin cannot stop it, nor can robots.txt.
- Single instance assumptions (nonces, limits, the 30 second copy of the rules) are written above; none weakens the
  guarantee that a claim earns nothing.
- Not done: RSA-PSS and other algorithms, `jwks_uri` and `cimd` discovery, the directory's signature, shared nonces
  and limits, per-collection policies, statistics by page.

## Alternatives considered

- **Trusting a registry of known IP ranges or User-Agents** (what most bot managers do): rejected, it is the unsigned
  trust the drafts exist to replace.
- **Verifying in the background only**: simpler for the request, but the first request of every agent would be
  unverified; the bounded wait is kept.
- **Storing each visit**: richer, but it is a log of what people read; counts answer what an administrator asks.
