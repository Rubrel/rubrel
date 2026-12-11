package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/server"
)

// Configuration, from the environment only (Technical.md, "Secrets").
const (
	databaseURLEnv = "RUBREL_DATABASE_URL"
	addrEnv        = "RUBREL_HTTP_ADDR"
	cursorKeyEnv   = "RUBREL_CURSOR_KEY"
	// unauthenticatedEnv set to "allow" lets every request through, until authentication lands
	// (ADR 0013). It is refused unless the server listens on a loopback address.
	unauthenticatedEnv = "RUBREL_API_UNAUTHENTICATED"
	defaultAddr        = "127.0.0.1:8080"
)

func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	command := "serve"
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "serve":
		return serve(ctx, getenv)
	case "openapi":
		doc, err := humaapi.OpenAPI()
		if err == nil {
			_, err = stdout.Write(doc)
		}
		return err
	}
	return fmt.Errorf("unknown command %q: want serve or openapi", command)
}

func serve(ctx context.Context, getenv func(string) string) error {
	addr := getenv(addrEnv)
	if addr == "" {
		addr = defaultAddr
	}
	authz, err := authorizer(getenv(unauthenticatedEnv), addr)
	if err != nil {
		return err
	}
	if getenv(databaseURLEnv) == "" {
		return fmt.Errorf("%s is not set", databaseURLEnv)
	}
	db, err := postgres.Open(ctx, getenv(databaseURLEnv))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := postgres.Migrate(ctx, db); err != nil {
		return err
	}
	cursorKey := getenv(cursorKeyEnv)
	if cursorKey == "" {
		slog.Warn(cursorKeyEnv + " is not set: pagination cursors stop working when the server restarts")
	}
	service := content.NewService(postgres.NewRepository(db), content.WithCursorKey([]byte(cursorKey)))
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	slog.Info("serving the API", "address", listener.Addr().String(), "path", humaapi.Prefix)
	return server.Serve(ctx, listener, server.Handler(server.Config{Content: service, Authorizer: authz}))
}

// authorizer is the deny-all default, or allow-all on a loopback address when explicitly asked for.
func authorizer(unauthenticated, addr string) (capability.Authorizer, error) {
	switch unauthenticated {
	case "":
		slog.Warn("authentication is not implemented yet: every API request is refused (401); set " +
			unauthenticatedEnv + "=allow to open the API on a loopback address for development")
		return api.DenyAll{}, nil
	case "allow":
		host, _, err := net.SplitHostPort(addr)
		if ip := net.ParseIP(host); err != nil || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return nil, fmt.Errorf("%s=allow is only accepted on a loopback address, not %q", unauthenticatedEnv, addr)
		}
		slog.Warn("the API is open to every request without authentication (" + unauthenticatedEnv + "=allow)")
		return api.AllowAll{}, nil
	}
	return nil, fmt.Errorf("%s must be empty or allow, not %q", unauthenticatedEnv, unauthenticated)
}
