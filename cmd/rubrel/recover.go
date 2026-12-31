package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/permission"
)

// recoverAdmin prints a new personal API token for an existing technical administrator, once: the way
// back in for one who lost theirs and has no passkey (ADR 0052). What could still bar the way goes: the
// authenticator app, the passkeys and the recovery codes of the account, and its open sessions (ADR 0096). Like `rubrel admin`, it runs on the
// server, where whoever can run it already holds the site.
//
//	rubrel recover <email>
func recoverAdmin(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: rubrel recover <email>")
	}
	email := args[0]
	if err := accounts.CheckEmail(email); err != nil {
		return fmt.Errorf("%q: %w", email, err)
	}
	db, err := openDatabase(ctx, getenv)
	if err != nil {
		return err
	}
	defer db.Close()
	store := authpg.NewStore(db)
	all, err := store.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range all {
		if !strings.EqualFold(a.Email, email) || !a.DisabledAt.IsZero() || !slices.Contains(a.Roles, "technical_admin") {
			continue
		}
		permissions := permission.NewService(store)
		set, err := permissions.For(ctx, a.ID)
		if err != nil {
			return err
		}
		e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: a.ID}, "accounts.recoverOnServer", a.ID)
		if err := store.ClearFactors(ctx, a.ID, e); err != nil {
			return fmt.Errorf("remove the second factors: %w", err)
		}
		_, secret, err := auth.NewService(store, permissions).CreateToken(ctx, auth.UserPrincipal(a.ID, set), auth.NewToken{
			Kind: auth.Personal, Name: "Recovery token (rubrel recover)", ExpiresAt: time.Now().Add(adminTokenLifetime),
		})
		if err != nil {
			return fmt.Errorf("create the token: %w", err)
		}
		_, err = fmt.Fprintln(stdout, secret.Reveal())
		return err
	}
	return fmt.Errorf("no enabled technical administrator has the email %s", email)
}
