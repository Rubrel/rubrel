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
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)
