# 0001. Laravel Go as the application foundation

- Status: Accepted
- Date: 2026-12-10
- Target version: MVP
- Source: `docs/DECISIONS.md`, `Foundation › Language and framework`

## Context

Rubrel must be distributed as a single binary that is safe and simple to host. The preliminary study compared several foundations, including a Rust variant; Laravel Go, announced on 2 December 2026, brings routing, authentication, sessions, queues, durable workflows, Inertia and Reverb to Go. It is in beta.

## Decision

The core is written in Go, on Laravel Go. Every Laravel Go component is isolated behind our own interfaces while the framework is in beta.

## Consequences

- Single binary, simple deployment, strong typing.
- Laravel Go APIs may change: no direct dependency outside the adapters.
- **License checked on 2026-12-10: MIT** (Laravel Holdings Inc.). The framework is the `go.laravel.com` module, hosted at `github.com/laravel/go-framework` (v0.3.0 of 2026-12-08). `github.com/laravel/go` is only the starter application, also MIT. Its 60 dependency modules, including the MySQL, PostgreSQL and SQLite drivers, are all on the ADR 0010 allowlist (go-licenses): Apache-2.0, BSD-2/3-Clause, MIT and MPL-2.0 (`go-sql-driver/mysql`). govulncheck reports no vulnerability.
- Requires Go 1.27 or later; 0.x versions: API breaks are possible with every release.
- Laravel Go v0.3.0 is in `go.mod` since 2026-12-16, behind `core/foundation` ([0059](0059-adopt-laravel-go-now.md)).
