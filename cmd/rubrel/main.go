// Command rubrel runs the Rubrel server.
//
//	rubrel [serve]   serve the API (configuration in the environment, see run.go)
//	rubrel admin     create the first administrator and print their API token (admin.go)
//	rubrel recover   print a new token for a technical administrator (recover.go)
//	rubrel openapi   print the OpenAPI document of the API
//	rubrel --help    print the usage
package main

//go:generate sh -c "go run . openapi > ../../api/openapi.json"

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdout)
	stop()
	if err != nil {
		slog.Error("rubrel stopped", "error", err)
		os.Exit(1)
	}
}
