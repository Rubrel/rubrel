# 0010. MIT license for the core, compatible dependencies only

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Structure › License`

## Context

RuBee publishes the core as open source and sells premium modules. A GPL or AGPL dependency would contaminate the distributed product.

## Decision

Core under the MIT license; premium modules under a RuBee commercial license; trademark in RuBee's name; CLA for contributions. Dependencies limited to: MIT, Apache-2.0, BSD, ISC, MPL-2.0, PostgreSQL.

## Consequences

- Blocking "dependency licenses" gate in CI (`harness/licenses-allowlist.txt`).
- Example: driver.js yes, Shepherd and Intro.js no (ADR 0029).
- The CLA remains to be written.
