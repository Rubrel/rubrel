# Security policy

## Reporting a vulnerability

Report it privately through GitHub:
**[Report a vulnerability](https://github.com/Rubrel/rubrel/security/advisories/new)** (the "Security" tab of the
repository). The report is not public: only you and the maintainers of the repository can read it.

Please do not open a public issue, a pull request or a discussion about it before a fix is published.

Useful in a report:

- the commit or version, and how the server is configured (without any real secret);
- the steps, request or file that show the problem, on an installation of your own;
- what an attacker gains, and what access they need first (visitor, API token, editor, administrator).

A partial report is better than none.

## Supported versions

Rubrel has no release yet.

| Version | Security fixes |
| --- | --- |
| `main`, latest commit | Yes |
| Any older commit, branch or fork | No: update to `main` |

This table will list versions from the first release on. Until then, Rubrel is not meant for production sites.

## What to expect

One person maintains Rubrel, on personal time. These are goals, not guarantees:

| Step | Goal |
| --- | --- |
| First answer | within 7 days |
| Assessment: confirmed or not, and how serious | within 14 days |
| Fix | as soon as possible, the most serious first; the advisory says where it stands |

If you have no answer after 7 days, write again in the same report.

Once a fix is on `main`, the advisory is published, with a CVE when one is justified and with your name if you want it.
Please allow 90 days before you publish on your own; if a flaw is already being exploited, say so and we will agree on a
shorter delay. There is no bug bounty.

## Scope

In scope: the code of this repository, such as the server, the admin, the REST API, the MCP server, uploads, webhooks,
the WordPress import, the demo theme and the container images.

Not a vulnerability by itself:

- what an account may do with the permissions it was given;
- the code of a theme: themes are trusted code, installed by whoever runs the site;
- a media address opened by someone who was given it: published addresses are public and cannot be guessed;
- a finding in a dependency with no way to reach it from Rubrel (still welcome as an ordinary issue).

Test on your own installation only, never on someone else's site or data.
