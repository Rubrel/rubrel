module github.com/rubrel/rubrel

go 1.27

toolchain go1.27.5

ignore (
	./admin/node_modules
	// Semgrep rule fixtures: deliberately vulnerable code, never built.
	./harness/semgrep
)

require github.com/santhosh-tekuri/jsonschema/v6 v6.0.3

require golang.org/x/text v0.45.0 // indirect
