module github.com/rubrel/rubrel

go 1.27

toolchain go1.27.5

ignore (
	./admin/node_modules
	// Semgrep rule fixtures: deliberately vulnerable code, never built.
	./harness/semgrep
)

require (
	github.com/danielgtaylor/huma/v2 v2.41.0
	github.com/jackc/pgx/v5 v5.13.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
	github.com/tus/tusd/v2 v2.10.4
	golang.org/x/exp v0.0.0-20260813180055-c1d0aacb2297
	golang.org/x/image v0.49.0
	golang.org/x/net v0.65.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/tus/lockfile v1.2.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
