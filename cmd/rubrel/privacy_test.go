package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/webhooks"
)

// Spec: ADR 0101: from the server, a person's data is printed, and erased only once the account is disabled
// and the word confirm is given; the log says it came from the command line.
func TestExportAndEraseFromTheCommandLine(t *testing.T) {
	ctx := t.Context()
	command, vars := twoPeople(t)
	out, err := command("export-person", "ED@example.com")
	var data map[string][]map[string]any
	if err != nil || json.Unmarshal([]byte(out), &data) != nil || data["account"][0]["email"] != "ed@example.com" {
		t.Fatalf("export-person = %s, %v", out, err)
	}
	if out, err = command("erase-person", "ed@example.com"); err != nil || !strings.Contains(out, `"erased": false`) {
		t.Fatalf("erase-person = %s, %v", out, err)
	}
	if out, err = command("erase-person", "ed@example.com", "confirm"); err == nil || out != "" {
		t.Fatalf("erasing an account in use = %s, %v", out, err)
	}
	db, err := openDatabase(ctx, env(vars))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, `UPDATE users SET disabled_at = now() WHERE email = 'ed@example.com'`); err != nil {
		t.Fatal(err)
	}
	if out, err = command("erase-person", "ed@example.com", "confirm"); err != nil || !strings.Contains(out, `"pseudonym": "erased-`) {
		t.Fatalf("erase-person confirm = %s, %v", out, err)
	}
	var lines int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action LIKE 'privacy.%' AND detail @> '{"via":"command line"}'`).Scan(&lines); err != nil || lines != 2 {
		t.Errorf("%d lines name the command line, %v; want 2", lines, err)
	}
	if err := purging(db, accounts.Retention{Audit: 365 * day}).Run(ctx); err != nil {
		t.Errorf("the purge = %v", err)
	}
}

// twoPeople creates ada@example.com and ed@example.com, and returns how to run a command on their database.
func twoPeople(t *testing.T) (command func(args ...string) (string, error), vars map[string]string) {
	t.Helper()
	vars = map[string]string{databaseURLEnv: testDatabaseURL(t)}
	command = func(args ...string) (string, error) {
		var out bytes.Buffer
		err := run(t.Context(), args, env(vars), &out)
		return out.String(), err
	}
	for _, email := range []string{"ada@example.com", "ed@example.com"} {
		if _, err := command("admin", email); err != nil {
			t.Fatal(err)
		}
	}
	return command, vars
}

// Spec: ADR 0101: a command that is not exactly right does nothing.
func TestPersonCommandsRefuse(t *testing.T) {
	command, _ := twoPeople(t)
	for _, args := range [][]string{{"export-person"}, {"erase-person"}, {"erase-person", "ada@example.com", "yes"},
		{"export-person", "nobody"}, {"export-person", "eve@example.com"}, {"erase-person", "eve@example.com", "confirm"}} {
		if _, err := command(args...); err == nil {
			t.Errorf("rubrel %q succeeded", args)
		}
	}
	if err := run(t.Context(), []string{"export-person", "ed@example.com"}, env(nil), io.Discard); err == nil {
		t.Error("an export without a database succeeded")
	}
}

// Spec: ADR 0101: retention has a default, and 0 keeps everything.
func TestRetentionSettings(t *testing.T) {
	keep, deliveries, err := readRetention(env(nil))
	if err != nil || keep != (accounts.Retention{Audit: 365 * day, Imports: 365 * day}) || deliveries != 30*day {
		t.Errorf("defaults = %+v, %v, %v", keep, deliveries, err)
	}
	keep, deliveries, err = readRetention(env(map[string]string{auditRetentionEnv: "0", importRetentionEnv: "7", webhookRetentionEnv: "0"}))
	if err != nil || keep != (accounts.Retention{Imports: 7 * day}) || deliveries != 0 {
		t.Errorf("settings = %+v, %v, %v", keep, deliveries, err)
	}
	for raw, want := range map[string]time.Duration{"0": webhooks.KeepForever, "5": 5 * day} {
		parts, err := newWebhooks(nil, env(map[string]string{webhookRetentionEnv: raw, webhooks.KeyEnv: strings.Repeat("k", 32)}))
		if err != nil || parts.dispatcher.Retention != want {
			t.Errorf("webhook retention %s = %+v, %v; want %v", raw, parts, err, want)
		}
	}
}
