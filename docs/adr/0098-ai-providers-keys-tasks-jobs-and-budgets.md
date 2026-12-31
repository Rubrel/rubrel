# 0098. AI layer: providers, keys, tasks, jobs and budgets

- Status: Proposed
- Date: 2026-12-30
- Deciders: Olivier delegated the choices of lane O ("take the most relevant decisions for users, security,
  reliability and quality"); they are proposed here for his review
- Target version: v1.0
- Refines: [0008](0008-ai-by-tasks-and-profiles-ai-writes-as-drafts.md), [0052](0052-accounts-audit-and-reauthentication.md), [0077](0077-signed-webhooks-and-the-outgoing-request-guard.md)

## Context

ADR 0008 decided that AI is organized by tasks with model profiles, that it writes drafts only, and that it
goes through a multi-provider gateway (Bifrost). The roadmap leaves the list of providers and the storage of
keys to the owner. Since then ADR 0077 gave the product one guarded way out, which no library may bypass.
Consent, privacy and the marks of the AI Act are in [ADR 0099](0099-ai-consent-privacy-and-marks.md).

## Decision

### Providers

- **Two protocols, written here, instead of a gateway.** This replaces the Bifrost of ADR 0008. `ai.Client` has
  two implementations: the Anthropic Messages API, and the OpenAI-compatible Chat Completions API, which OpenAI,
  Mistral, Ollama and vLLM speak. Each is a hundred lines of HTTPS and JSON: no SDK enters the supply chain, and
  every request goes through `core/outbound`.
- **A provider is a row**: a name, a protocol, an address, a default model. The models proposed by the form are a
  starting point, not a fallback at call time: a model is always configuration.
- **HTTPS, or the operator's own network.** Plain HTTP is accepted only towards the ranges of
  `RUBREL_OUTBOUND_NETWORKS`, and never carries a key. As ADR 0077 says, only the operator widens the guard,
  from the environment: no screen can allow an internal address. `RUBREL_OUTBOUND_PORTS` replaces 80 and 443,
  so a site that uses both a local Ollama and a remote provider sets `443,11434`.
- Redirects are not followed, an exchange lasts 90 seconds at most, and an answer over 4 MiB is refused.

### Keys

- **Sealed in the database** with AES-256-GCM, a nonce per record, and a key derived from `RUBREL_SECRET_KEY` by
  HKDF-SHA-256 for this use alone. Without `RUBREL_SECRET_KEY` no key is stored.
- **Bound to their destination.** The provider's identifier, protocol and address are authenticated with the key.
  Changing the protocol or the address forgets the key and the consent in the same transaction, so nobody can
  point a stored key at a server of their own, not even by editing the row.
- **Write-only.** No route returns a key; the admin shows the last four characters of a key of twenty or more. A
  key is redacted in logs, formatting and JSON, and what a provider says of a failure is never kept: its message
  can quote the key or the content. Rotation is setting a new key; the old one is overwritten.
- **From the environment** as an alternative: `RUBREL_AI_ANTHROPIC_KEY`, and `RUBREL_AI_OPENAI_KEY` with
  `RUBREL_AI_OPENAI_URL`. Such a key goes to the origin the operator tied it to, whatever is typed in the admin.
- Changing `RUBREL_SECRET_KEY` makes stored keys unreadable: the admin says so and they are entered again.

### Who decides

- `settings.manage` with scope all, which the site administrator holds and no token can, on signed-in routes
  under `/api/v1/admin/ai/`. Everything but reading and revoking asks for a fresh proof of identity. Every
  change, connection test and refusal is an audit line of the AI category, with the host and never the address.

### Tasks, jobs and budgets

- **`TaskRunner`** runs typed tasks: alternative text, summary, title, translation, proofreading, classification.
  A profile per task gives the provider, the model, the token limit and optional settings. Instructions are
  versioned files of the repository with golden tests. Content travels as delimited data the instructions say
  never to obey, and the model has no tool. An answer that does not fit the task's JSON Schema is refused.
- **`ai_jobs`** is the queue and the log: a tick on each instance claims rows with `FOR UPDATE SKIP LOCKED` and a
  lease longer than a call. The consent is read again right before each request, and whatever ends a consent
  cancels the jobs of the provider in the same transaction. What is sent is kept in the job as the person who
  asked could read it, and emptied when the job ends. Ended jobs are forgotten after 30 days; `ai_calls`, one row
  per request, stays.
- **A job whose worker died is failed**, not taken again: its request may have been answered, and billed.
- **Budgets** are per site and month and per task, in tokens and in an amount computed from prices the
  administrator enters: a provider does not tell its own. The worst case (one token per byte sent, the longest
  answer) is reserved in the database before the request leaves and settled afterwards, so that several workers
  cannot overspend together. A request that could pass a limit is refused. A site starts with a limit of one
  million tokens a month. A limit in money refuses a model whose price is unknown.
- **Retries** only when the provider did no work (429, 5xx, no connection). A request that left and was not
  answered may be billed: it keeps its reservation and is not sent again by itself.
- **Evaluations** live in `harness/evals/`, replayed in CI against a deterministic fake provider, and by hand
  against a real one.

## Consequences

- A protocol is maintained here when a provider changes it. The contract is small (one question, one JSON answer),
  and the request bodies are pinned by tests.
- `harness/golangci.yml` lists `core/ai/postgres` among the adapters that may use the database driver, like the
  other stores.
- `outbound.Policy` gains `OnlyNetworks`, which only narrows.
- Calls to AI providers, keys and a migration are sensitive zones: human review required.
