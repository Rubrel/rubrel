package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/permission"
)

// adminTokenLifetime is how long the first administrator's token works; they create others with it.
const adminTokenLifetime = 90 * 24 * time.Hour

// createAdmin creates the technical administrator of a new site and prints a personal API token for
// them, once. It runs on the server, with access to the database: whoever can run it already holds the
// site, so it needs no other proof. The token is the only output, so it can be captured by a script.
//
//	rubrel admin <email> [name]
func createAdmin(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) == 0 || len(args) > 2 {
		return errors.New("usage: rubrel admin <email> [name]")
	}
	// The name defaults to the email: the last argument is the name, the first the email.
	var email, name string
	for i, arg := range args {
		if i == 0 {
			email = arg
		}
		name = arg
	}
	if err := accounts.CheckEmail(email); err != nil {
		return fmt.Errorf("%q: %w", email, err)
	}
	db, err := openDatabase(ctx, getenv)
	if err != nil {
		return err
	}
	defer db.Close()
	store := authpg.NewStore(db)
	userID, err := store.CreateUser(ctx, email, name)
	if err != nil {
		return fmt.Errorf("create the user %s: %w", email, err)
	}
	role, err := store.RoleByHandle(ctx, "technical_admin")
	if err != nil {
		return fmt.Errorf("find the technical administrator role: %w", err)
	}
	operator := audit.Actor{Kind: audit.User, ID: userID}
	event := audit.New(ctx, operator, "users.roles", userID)
	if err := store.SetUserRoles(ctx, userID, []int64{role.ID}, event); err != nil {
		return fmt.Errorf("give the administrator role: %w", err)
	}
	permissions := permission.NewService(store)
	set, err := permissions.For(ctx, userID)
	if err != nil {
		return err
	}
	tokens := auth.NewService(store, permissions)
	_, secret, err := tokens.CreateToken(ctx, auth.UserPrincipal(userID, set), auth.NewToken{
		Kind:      auth.Personal,
		Name:      "First administrator token (rubrel admin)",
		ExpiresAt: time.Now().Add(adminTokenLifetime),
	})
	if err != nil {
		return fmt.Errorf("create the token: %w", err)
	}
	_, err = fmt.Fprintln(stdout, secret.Reveal())
	return err
}
