package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stylesgen checks a theme's styles.json and writes its stylesheet (ADR 0043).

func copyTheme(t *testing.T, styles string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "blocks"), 0o750); err != nil {
		t.Fatal(err)
	}
	hero, err := os.ReadFile("../../themes/demo/blocks/hero.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"styles.json": []byte(styles), "blocks/hero.schema.json": hero} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRunWritesTheStylesheet(t *testing.T) {
	demo, err := os.ReadFile("../../themes/demo/styles.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := copyTheme(t, string(demo))
	var out bytes.Buffer
	if err := run([]string{"-theme", dir}, &out); err != nil {
		t.Fatal(err)
	}
	css, err := fs.ReadFile(os.DirFS(dir), "generated/styles.css")
	if err != nil || !bytes.HasPrefix(css, []byte("@layer rubrel.theme")) {
		t.Fatalf("stylesheet %q, %v", css[:min(len(css), 40)], err)
	}
	if !strings.Contains(out.String(), "served as styles.") {
		t.Errorf("output %q", out.String())
	}
}

func TestRunReportsProblems(t *testing.T) {
	var out bytes.Buffer
	if err := run(nil, &out); err == nil {
		t.Error("-theme is required")
	}
	if err := run([]string{"-nope"}, &out); err == nil {
		t.Error("unknown flags are refused")
	}
	if err := run([]string{"-theme", t.TempDir()}, &out); err == nil {
		t.Error("a theme without styles.json is refused")
	}
	dir := copyTheme(t, `{"version": 2}`)
	err := run([]string{"-theme", dir}, &out)
	if err == nil || !strings.Contains(err.Error(), "styles.json: /version") {
		t.Errorf("errors name the file and path: %v", err)
	}
	broken := copyTheme(t, `{}`)
	if err := os.WriteFile(filepath.Join(broken, "blocks", "bad.schema.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-theme", broken}, &out); err == nil || !strings.Contains(err.Error(), "bad.schema.json") {
		t.Errorf("a broken block schema is named: %v", err)
	}
}

func TestCliReturnsAnExitStatus(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := cli(nil, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "-theme is required") {
		t.Errorf("code %d, stderr %q", code, errOut.String())
	}
	demo, err := os.ReadFile("../../themes/demo/styles.json")
	if err != nil {
		t.Fatal(err)
	}
	if code := cli([]string{"-theme", copyTheme(t, string(demo))}, &out, &errOut); code != 0 {
		t.Errorf("code %d, stderr %q", code, errOut.String())
	}
}

func TestRunReportsWriteFailures(t *testing.T) {
	demo, err := os.ReadFile("../../themes/demo/styles.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := copyTheme(t, string(demo))
	// "generated" is a file, so the output folder cannot be created.
	if err := os.WriteFile(filepath.Join(dir, "generated"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"-theme", dir}, &out); err == nil {
		t.Error("an unwritable output folder is an error")
	}
	dir = copyTheme(t, string(demo))
	// "generated/styles.css" is a folder, so the stylesheet cannot be written.
	if err := os.MkdirAll(filepath.Join(dir, "generated", "styles.css"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-theme", dir}, &out); err == nil {
		t.Error("an unwritable stylesheet is an error")
	}
}
