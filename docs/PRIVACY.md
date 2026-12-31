# Personal data

What a Rubrel site knows of people, where it keeps it, for how long, and how to hand it over or erase it.
The decisions are in [ADR 0101](adr/0101-personal-data-backups-metrics-and-memory.md). This page describes the software. Who
the controller is, the legal basis, the notice to give and the time to answer a request are the site owner's to settle.

Rubrel sends none of this anywhere by itself. Two exceptions are the operator's choice: the backups they make, and the
logs and traces they collect. Neither holds an address, an email or a token (ADR 0083, 0087).

## Inventory

A test (`TestEveryColumnNamingAPersonIsKnown`) fails when a migration adds a column that names a person and this page,
the export or the erasure does not know of it. It cannot see inside a JSON document: whoever stores a person there adds it by hand.

| Table | What it holds of a person | Kept | Erasure |
| --- | --- | --- | --- |
| `users` | Email, name, dates of creation and disabling | Until erased | Deleted |
| `user_roles` | Their roles | With the account | Deleted |
| `api_tokens` | Name, first characters, limits, dates; the secret as a hash | With the account, revoked or not: the log names them | Deleted |
| `api_token_addresses` | Every IP address a token was used from | Until the token expires or is revoked | Deleted |
| `sessions` | IP address, browser, dates; the secret as a hash | 12 hours at most | Deleted |
| `passkeys` | Name, public key, dates | Until removed | Deleted |
| `recovery_codes` | Hashes | Until used or replaced | Deleted |
| `invitations` | The hash and expiry of a sign-in code | Until used or expired | Deleted |
| `webauthn_ceremonies` | A passkey challenge in progress | Minutes | Deleted |
| `passwords` | An Argon2id hash, and when it was set | Until removed or replaced | Deleted |
| `identities` | Their account at the identity provider: issuer, identifier, email, dates | Until removed | Deleted |
| `sso_requests` | A trip to the provider in progress | Minutes | Deleted |
| `totp_factors` | The secret of their authenticator app, sealed, and when it was added | Until removed | Deleted |
| `sign_in_challenges` | A sign-in waiting for its second step | Minutes | Deleted |
| `help_tours_seen` | Guided tours seen | With the account | Deleted |
| `entry_locks` | Name, entry being edited | Until the editor closes, a day at most | Deleted |
| `entries` | Who wrote it, who scheduled it | With the content | Pseudonym |
| `entry_revisions` | Who wrote each version | With the content | Pseudonym; autosaves deleted |
| `schema_revisions` | Who changed the model | With the model | Pseudonym |
| `assets` | Who uploaded it | With the file | Pseudonym |
| `media_searches` | Who saved it | Until deleted | Pseudonym |
| `entry_templates` | Who saved it | Until deleted | Emptied |
| `help_entries` | Who wrote the help text | Until replaced | Pseudonym |
| `import_runs` | Who started it; the names of the WordPress authors in its report | `RUBREL_IMPORT_RETENTION_DAYS`, 365 by default | Pseudonym |
| `site_settings` | Who accepted a module (key `extensions`) | Until the module is withdrawn | Pseudonym |
| `ai_consents` | Who agreed to send data to an AI provider, and who withdrew it | For good: it is the proof of the agreement | Pseudonym |
| `ai_jobs` | Who asked a task of AI | 30 days after it ended | Pseudonym; what is under way is stopped |
| `ai_suggestions` | Who asked for it, who approved or rejected it; the texts are those of the entry or the file | Approved: with the entry or the file. Others: 30 days | Approved, or asked by someone else: pseudonym, the text stays, being that of the content. Asked by the person and not approved: deleted |
| `audit_log` | Who did what, when, from which IP address; the identifier at the provider of an account that was linked, even once removed | `RUBREL_AUDIT_RETENTION_DAYS`, 365 by default | Pseudonym, for the identifier at the provider too; address removed |

Two more hold none, and are kept for a time all the same: `webhook_deliveries` (`RUBREL_WEBHOOK_RETENTION_DAYS`, 30 by
default) and `agent_traffic` (counts, a setting of the admin). `ai_providers` (addresses of services, and their API keys, sealed), `ai_settings` and `ai_calls` (what each request used)
hold none either. Visitors of the public site leave nothing in the
database: no account, no cookie, no address. A failed sign-in leaves its address in the audit log, under no name.

**What Rubrel cannot know**: names, portraits, quotes or contact details written *in* entries and files, including the
author names a WordPress import puts in a text field. They are content: search for them and edit them.
If an administrator adds an AI provider and agrees to it, content, with the names in it, may be sent there; accounts, emails, tokens and
the audit log never are ([ADR 0099](adr/0099-ai-consent-privacy-and-marks.md)).

## Handing it over, and erasing it

Both need the permission `privacy.manage`, which only the technical administrator holds until a role is given it, a
recent proof of identity, and no fewer rights than the person has. Everyone may export their own data. Tokens may do
neither. Each is written to the audit log.

| | API (a signed-in session) | Command line, on the server |
| --- | --- | --- |
| Export, as JSON | `POST /api/v1/admin/users/{id}/export` | `rubrel export-person <email>` |
| What erasing would change | `POST /api/v1/admin/users/{id}/erasure/preview` | `rubrel erase-person <email>` |
| Erase | `POST /api/v1/admin/users/{id}/erasure` with `{"confirm": "<email>"}` | `rubrel erase-person <email> confirm` |

The export holds no password, token or hash, and not who else acted on the account.

To erase someone:

1. **Export first** if they asked for their data too.
2. **Disable the account.** An account in use is not erased, and nobody disables their own: the last technical
   administrator therefore cannot be erased.
3. Read the preview, then erase. **It cannot be undone.** What they wrote stays, under a random pseudonym such as
   `erased-k3v9…` that leads back to nobody; the audit log keeps what was done, when, and by what kind of actor.
4. **Backups still hold them** until they are rotated. Note the email in a register kept outside the site, and erase
   again after restoring an older backup.

## Retention

An hourly task forgets what is past its time. Each setting is a number of days, or `0` to keep everything.

**Before upgrading an older site**, set to `0` what you want to keep: the first start with this version deletes the lines
of the log and the import reports that are already older than their retention.

| Variable | Default | Least |
| --- | --- | --- |
| `RUBREL_AUDIT_RETENTION_DAYS` | 365 | 30 |
| `RUBREL_IMPORT_RETENTION_DAYS` | 365 | 1 |
| `RUBREL_WEBHOOK_RETENTION_DAYS` | 30 | 1 |

They are variables of the server and not settings of the admin, so that an account taken over cannot shorten the log
of what it did. The database itself refuses to forget a line of the log younger than 30 days. A purge of the log leaves
a line saying how many went.
