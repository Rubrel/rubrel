package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth/accounts"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/foundation"
)

// How long what is kept for a time is kept, in days; 0 keeps it for good (ADR 0101, docs/PRIVACY.md). They are
// the operator's, not a setting of the admin: an account taken over cannot shorten the log of what it did.
const (
	auditRetentionEnv   = "RUBREL_AUDIT_RETENTION_DAYS"
	importRetentionEnv  = "RUBREL_IMPORT_RETENTION_DAYS"
	webhookRetentionEnv = "RUBREL_WEBHOOK_RETENTION_DAYS"

	day              = 24 * time.Hour
	defaultRetention = 365
	maxRetention     = 3650
)

// retentionDays reads a retention, 0 for none.
func retentionDays(getenv func(string) string, name string, fallback, least int) (time.Duration, error) {
	raw := getenv(name)
	if raw == "" {
		return time.Duration(fallback) * day, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n != 0 && (n < least || n > maxRetention) {
		return 0, fmt.Errorf("%s must be a number of days from %d to %d, or 0 to keep everything, not %q", name, least, maxRetention, raw)
	}
	return time.Duration(n) * day, nil
}

// readRetention reads every retention of the environment.
func readRetention(getenv func(string) string) (keep accounts.Retention, deliveries time.Duration, err error) {
	var auditErr, importErr, hookErr error
	keep.Audit, auditErr = retentionDays(getenv, auditRetentionEnv, defaultRetention, int(accounts.MinAuditRetention/day))
	keep.Imports, importErr = retentionDays(getenv, importRetentionEnv, defaultRetention, 1)
	deliveries, hookErr = retentionDays(getenv, webhookRetentionEnv, 30, 1)
	return keep, deliveries, errors.Join(auditErr, importErr, hookErr)
}

// purging forgets, every hour, what is past its retention, and the sessions, codes and challenges that have
// expired. Several instances may run it.
func purging(db *database.Pool, keep accounts.Retention) foundation.Tick {
	store := authpg.NewStore(db)
	return foundation.Tick{Name: "privacy-purge", Every: time.Hour, Immediately: true,
		Run: func(ctx context.Context) error { return store.Purge(ctx, time.Now(), keep) }}
}

// withPerson runs f on the account with an email. Like `rubrel recover`, it needs no proof of identity:
// whoever runs it on the server already holds the site. The log says that it came from there.
func withPerson(ctx context.Context, email string, getenv func(string) string, f func(*authpg.Store, accounts.Account) error) error {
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
		if strings.EqualFold(a.Email, email) {
			return f(store, a)
		}
	}
	return fmt.Errorf("no account has the email %s", email)
}

func fromCommandLine(ctx context.Context, action, target string) audit.Event {
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "system"}, action, target)
	e.Detail = json.RawMessage(`{"via":"command line"}`)
	return e
}

// exportPerson prints what the site knows of a person, as JSON (ADR 0101).
//
//	rubrel export-person <email>
func exportPerson(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: rubrel export-person <email>")
	}
	return withPerson(ctx, args[0], getenv, func(store *authpg.Store, a accounts.Account) error {
		data, err := store.PersonalData(ctx, a.ID, fromCommandLine(ctx, accounts.ActionExport, a.ID))
		if err == nil {
			_, err = fmt.Fprintf(stdout, "%s\n", data)
		}
		return err
	})
}

// erasePerson says what erasing a person would change, and does it only when asked to (ADR 0101).
//
//	rubrel erase-person <email> [confirm]
func erasePerson(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	confirmed := len(args) == 2 && args[1] == "confirm"
	if len(args) != 1 && !confirmed {
		return errors.New("usage: rubrel erase-person <email> [confirm]")
	}
	return withPerson(ctx, args[0], getenv, func(store *authpg.Store, a accounts.Account) error {
		answer := map[string]any{"erased": confirmed}
		var e accounts.Erasure
		var err error
		if confirmed {
			e, err = store.Erase(ctx, a.ID, fromCommandLine(ctx, accounts.ActionErase, ""))
			answer["pseudonym"] = e.Pseudonym
		} else {
			e, err = store.PreviewErasure(ctx, a.ID)
			answer["next"] = "nothing was changed: disable the account, then add the word confirm"
		}
		if err != nil {
			return err
		}
		answer["changed"] = e.Changed
		out := json.NewEncoder(stdout)
		out.SetIndent("", "  ")
		return out.Encode(answer)
	})
}
