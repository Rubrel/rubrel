# Rubrel — v1 starter kit

Open-source CMS in Go (Laravel Go + PostgreSQL), designed for AI, backed by RuBee.
This kit gathers everything decided so far to start the repository of the first version.

## Contents

| Folder | What it contains | Use |
| --- | --- | --- |
| `AGENTS.md` | Working rules for code agents (and humans) | At the root of the future repository, as is |
| `docs/DECISIONS.md` | The decisions made, with their rationale | Starting point for the repository's ADRs |
| `docs/GETTING-STARTED.md` | Recommended start order, from POC to alpha | Roadmap for the first weeks |
| `docs/LARAVEL-GO.md` | Laravel Go mapped to Rubrel's concerns, boundaries, migration plan and open questions (ADR 0059) | Read before moving a layer or upgrading the framework |
| `docs/specs/` | Location of the specifications (project dossier to export here) | See "Reference documents" |
| `design/design-system/` | Rubrel brand guidelines: brand book (`README.md`), `tokens.json`, fonts, logos, reference components | Visual source of truth |
| `design/mockups/` | 6 admin screens (including Agents) as standalone HTML + PNG screenshots | Integration reference |
| `tools/gen_theme.py` | Generator of the CSS theme from the tokens | After any change to `tokens.json` |
| `admin/theme/` | `rubrel.css` (Tailwind 4 + shadcn/ui variables, light/dark themes, density), fonts, `components.json` | Imported as is by `admin/src/app.css` (never copied: a single source) |

## Starting the admin with the theme

`admin/src/app.css` imports Tailwind then `admin/theme/rubrel.css` directly: the theme is never copied,
it is regenerated from the tokens (`make generate`), and the `generate-check` gate rejects any change made by hand.

```css
@import "tailwindcss";
@import "../theme/rubrel.css";
```

shadcn/ui is not initialized yet (step 2): `npx shadcn@latest init`, then replace `admin/components.json` with
`admin/theme/components.json` and add the components (`button input select dialog command sheet tabs table badge tooltip`).

- "Ink" dark theme: `class="dark"` (or `data-theme="dark"`) on `<html>`.
- Compact density: `data-density="compact"`; use `h-(--control-h)` and `h-(--row-h)` for controls and rows.
- White label: only `--primary` can be overridden per client, rejected if the contrast is below 4.5:1.
- Useful classes: `font-display`, `text-title-1`, `bg-assist-soft`, `text-assist`, `shadow-overlay`, `rounded-sm`.

`rubrel.css` is generated from `design/design-system/tokens.json` (regenerate with `python3 tools/gen_theme.py`): change the tokens, not the CSS.

## Reference documents (online)

- Project dossier (vision and functional, technical, agent-driven development, harness): https://claude.ai/artifact/QcpZGKGXC8QcDVaJDr2rY6
- Preliminary study (choice of building blocks, comparisons, sources): https://claude.ai/artifact/SrCDWcktp6ZqsvKJ1noWsf
- Design system (living version, still titled "Lettrine"): https://claude.ai/artifact/5BkfnNaQruHy2FNg2TsiaD
- Admin mockups (living version, clickable prototype): https://claude.ai/artifact/TGo6UGbyjFdByCYQDBXRFv

So that agents can access them offline, export both documents as Markdown (⋯ menu › Export, all tabs) into `docs/specs/`.

## To do before opening the repository

- Redesign the logo for the Rubrel name (`design/design-system/assets/Logos/`, ADR 0032 and 0035).
- Check the availability of the "Rubrel" trademark (INPI, EUIPO) and of the domain name, then register them in RuBee's name.
- ~~Check the license of Laravel Go and that of Extism~~: done on 2026-12-10 (MIT; BSD-3-Clause), see ADR 0001 and 0009.
- Put in writing: assignment of Olivier's rights to RuBee, agreement with the AmphiBee partners, no use of AmphiBee resources (lawyer and accountant).

## Developing

Prerequisites: Go (version from `go.mod`, downloaded automatically by the toolchain), Node (version from `.nvmrc`), Python 3, GNU Make.

```bash
make check        # every harness gate, exactly like CI
make go-check     # Go: build, test -race with coverage (harness/coverage.txt), golangci-lint (gocognit, dupl, gosec, depguard…), govulncheck, licenses
make front-check  # admin: Vite build, Vitest, ESLint, Prettier, jscpd, npm licenses, size budgets, axe via Playwright
make sec-check    # security: gitleaks (history + working tree), osv-scanner (all lockfiles), Semgrep in-house rules
make generate     # regenerates generated code (go generate, CSS theme); generate-check verifies it is up to date
```

The PostgreSQL integration tests run when `RUBREL_TEST_DATABASE_URL` points to a **throwaway** database (they drop and
recreate the content tables). Without it they are skipped and `make go-test` fails the coverage gate (the
PostgreSQL adapter counts as uncovered), so set it before `make check`. CI always sets it.

```bash
docker run -d --name rubrel-test-pg -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=rubrel_test \
  -p 127.0.0.1:55432:5432 pgvector/pgvector:pg18
export RUBREL_TEST_DATABASE_URL="postgres://postgres@127.0.0.1:55432/rubrel_test?sslmode=disable"
```

### Trying the admin

```bash
docker run -d --name rubrel-dev-admin -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=rubrel \
  -p 127.0.0.1:55470:5432 pgvector/pgvector:pg18
export RUBREL_DATABASE_URL="postgres://postgres@127.0.0.1:55470/rubrel?sslmode=disable"
make build                                  # the binary, with the admin inside
./bin/rubrel admin you@example.com          # prints your API token, once
# the theme gives entries their pages, their preview and its blocks in the editor (needs Node 26 on PATH);
# RUBREL_MCP=on serves MCP at /mcp (docs/MCP.md)
RUBREL_MCP=on RUBREL_THEME_DIR=themes/demo RUBREL_HTTP_ADDR=127.0.0.1:8094 ./bin/rubrel
```

Open <http://127.0.0.1:8094/admin/> in a Chromium-based browser (the one tested) and sign in with the
token. Safari refuses the `Secure` session cookie over plain HTTP (ADR 0046). The demo editor still runs
with no server: `cd admin && npm run build && npx vite preview`.

To try everything, give the server a media directory, the site's public address and the origin passkeys
are bound to. Passkeys need a host name: open the admin at `localhost`, not `127.0.0.1`.

```bash
RUBREL_MCP=on RUBREL_THEME_DIR=themes/demo RUBREL_HTTP_ADDR=127.0.0.1:8094 \
  RUBREL_MEDIA_DIR=$PWD/var/media \
  RUBREL_SITE_URL=http://localhost:8094 \
  RUBREL_PASSKEY_ORIGIN=http://localhost:8094 \
  ./bin/rubrel
```

| Variable | Meaning |
| --- | --- |
| `RUBREL_MEDIA_DIR` | Turns the media library on: where uploads and renditions are kept (details below). |
| `RUBREL_SITE_URL` | Public origin of the site, used in canonical addresses, the sitemap and `llms.txt` (details below). |
| `RUBREL_PASSKEY_ORIGIN` | Turns passkeys on (F-USR-02, ADR 0052): the public origin of the admin, `https://host`, or `http://localhost:port` in development. A passkey only works at the origin it was made at. |
| `GOMEMLIMIT` | The server's soft memory limit, 128 MiB when unset ([ADR 0058](docs/adr/0058-server-memory-limit-and-page-cache-budget.md)). Raise it for a large site (`512MiB`), or remove it (`off`). |
| `RUBREL_SECRET_KEY` | At least 32 characters: the key that seals webhook signing secrets (ADR 0077), authenticator app secrets (ADR 0096) and AI provider keys (ADR 0098) in the database. Without it, none can be stored and no webhook is sent. Keep it: with another key, the codes of existing apps are refused and stored AI keys cannot be read. |
| `RUBREL_AI_ANTHROPIC_KEY`, `RUBREL_AI_OPENAI_KEY`, `RUBREL_AI_OPENAI_URL` | AI provider keys given by the operator instead of the admin (ADR 0098). The second goes to OpenAI, or to the `https://` origin the third names, and nowhere else. AI stays off until an administrator adds a provider and agrees to what is sent. |
| `RUBREL_OIDC_ISSUER`, `RUBREL_OIDC_CLIENT_ID`, `RUBREL_OIDC_CLIENT_SECRET` | Turn single sign-on on (ADR 0097) with an OpenID Connect provider: its issuer address, and the client registered there with the return address `<origin of the admin>/admin/`. The origin is `RUBREL_PASSKEY_ORIGIN`, else `RUBREL_SITE_URL`. A provider on a private network also needs `RUBREL_OUTBOUND_NETWORKS`. |
| `RUBREL_OIDC_NAME`, `RUBREL_OIDC_SCOPES` | What the button calls the provider, and the scopes to ask for (default `openid email profile`). |
| `RUBREL_OIDC_ROLES_CLAIM`, `RUBREL_OIDC_ROLES` | Let the provider decide roles: the claim (`groups`, `realm_access.roles`) and `value=role; value=role`. These roles follow the claim at each sign-in. |
| `RUBREL_OIDC_CREATE_ACCOUNTS` | `true` creates an account for whoever the provider gives a role and a verified email. Off by default: people link their account from their profile. |
| `RUBREL_OUTBOUND_HOSTS`, `RUBREL_OUTBOUND_PORTS`, `RUBREL_OUTBOUND_NETWORKS` | Operator allowances for the outgoing-request guard (ADR 0077), comma separated: hosts, ports, and CIDR networks that webhooks may reach beyond the public internet on ports 80 and 443. |

Create the first passkey from "Your profile" after signing in with the token; its recovery codes are
shown once. An authenticator app can be added there too: it is asked for when you sign in without a passkey. Roles
that manage the site need one of the two
([ADR 0096](docs/adr/0096-second-factor-with-authenticator-apps.md)). `./bin/rubrel recover <email>` gives a technical
administrator a new token and removes their passkeys, password, authenticator app and links to a sign-in provider. Passwords are off until someone
turns them on in the admin, under the roles ([ADR 0097](docs/adr/0097-passwords-and-single-sign-on.md)).

### Media library

The media library (F-MED-01, [ADR 0049](docs/adr/0049-media-library-uploads-renditions-and-serving.md)) is on when
`RUBREL_MEDIA_DIR` names a directory the server may write to. Nothing else is needed in development: images are
resized by the server itself (JPEG or PNG, no WebP or AVIF, GIF animations show their first frame).

```bash
RUBREL_MEDIA_DIR=$PWD/var/media RUBREL_THEME_DIR=themes/demo RUBREL_HTTP_ADDR=127.0.0.1:8094 ./bin/rubrel
```

| Variable | Meaning |
| --- | --- |
| `RUBREL_MEDIA_DIR` | Where uploads and renditions are kept. Unset, there is no media library. Back it up with the database. |
| `RUBREL_MEDIA_MAX_SIZE` | Largest upload in bytes (default 2147483648). |
| `RUBREL_MEDIA_URL` | Separate origin for public media, pointing at this server or a CDN in front of it (recommended in production). |
| `RUBREL_IMGPROXY_URL`, `_KEY`, `_SALT`, `_SOURCE` | imgproxy, for WebP and AVIF. `_SOURCE=local:///` with `IMGPROXY_LOCAL_FILESYSTEM_ROOT` set to `RUBREL_MEDIA_DIR`; `_KEY` and `_SALT` are imgproxy's own hex values. |

Media addresses are public to whoever holds them: they cannot be guessed, but do not upload confidential files.

### Public site

Set `RUBREL_SITE_URL` to the public origin of the site, such as `https://example.com`: canonical
addresses, `/sitemap.xml`, `llms.txt` and structured data are written with it, never with the request's
`Host`. Without it there is no sitemap and no canonical address. On an https site every response asks
browsers to stay on https (HSTS).

The site's name and description, `llms.txt`, the Content Signals of `robots.txt` and the redirects are
set in the admin, under "Site": General, Redirects and AI usage (ADR 0051), and the agents' policy and visits under
"Agent traffic" (ADR 0085). Each entry has its own title, description,
canonical address and "hide from search engines" switch.

| Location | Role |
| --- | --- |
| `harness/` | Harness thresholds and allowlists (protected zone: tighten yes, loosen never without Olivier) |
| `docs/adr/` | Architecture decisions, index in `docs/adr/README.md` |
| `core/` | Go core |
| `.github/` | CI (only calls `Makefile` targets) and PR template with mandatory spec reference |
