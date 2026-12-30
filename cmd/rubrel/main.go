// Command rubrel runs the Rubrel server.
//
//	rubrel [serve]   serve the API (configuration in the environment, see run.go)
//	rubrel admin     create the first administrator and print their API token (admin.go)
//	rubrel recover   print a new token for a technical administrator (recover.go)
//	rubrel export-person, erase-person   what the site knows of a person (privacy.go)
//	rubrel openapi   print the OpenAPI document of the API
//	rubrel check     check the configuration and report every mistake
//	rubrel health    ask the server running here whether it is alive (a container health check)
//	rubrel --help    print the usage
package main

//go:generate sh -c "go run . openapi > ../../api/openapi.json"
//go:generate sh -c "go run ../../tools/tsclient < ../../api/openapi.json > ../../sdk/typescript/src/generated.ts"

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	getenv, err := newGetenv(os.Environ())
	setupLogging(getenv, os.Stderr)
	if err == nil {
		err = run(ctx, os.Args[1:], getenv, os.Stdout)
	}
	stop()
	if err != nil {
		slog.Error("rubrel stopped", "error", err)
		os.Exit(1)
	}
}
