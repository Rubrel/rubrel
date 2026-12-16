package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const sampleProfile = `mode: atomic
example.com/m/core/a/a.go:1.1,2.2 3 1
example.com/m/core/a/a.go:3.1,4.2 1 0
example.com/m/core/services/s.go:1.1,2.2 4 0
example.com/m/core/services/s.go:1.1,2.2 4 2
example.com/m/core/services/s.go:3.1,4.2 6 0
`

func TestParseProfileMergesDuplicateBlocks(t *testing.T) {
	total, per, err := ParseProfile(strings.NewReader(sampleProfile))
	if err != nil {
		t.Fatal(err)
	}
	if total != (Counts{Covered: 7, Total: 14}) {
		t.Fatalf("total = %+v", total)
	}
	if got := per["example.com/m/core/a"]; got != (Counts{Covered: 3, Total: 4}) {
		t.Fatalf("core/a = %+v", got)
	}
	if got := per["example.com/m/core/services"]; got != (Counts{Covered: 4, Total: 10}) {
		t.Fatalf("core/services = %+v", got)
	}
}

func TestParseProfileRejectsMalformedLines(t *testing.T) {
	for _, line := range []string{"nonsense", "a.go:1.1,2.2 x 1", "a.go:1.1,2.2 1 y", "nocolon 1 1"} {
		if _, _, err := ParseProfile(strings.NewReader("mode: set\n" + line + "\n")); err == nil {
			t.Errorf("%q: expected an error", line)
		}
	}
}

func TestParseConfig(t *testing.T) {
	cfg, err := ParseConfig(strings.NewReader("# comment\ntotal 80\nbaseline 75.5 # ratchet\n\npackage 90 /services$\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Total != 80 || cfg.Baseline != 75.5 || len(cfg.Packages) != 1 || cfg.Packages[0].Min != 90 {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestParseConfigRejectsInvalidFiles(t *testing.T) {
	cases := map[string]string{
		"missing baseline":  "total 80\n",
		"missing total":     "baseline 80\n",
		"duplicate":         "total 80\ntotal 70\nbaseline 1\n",
		"out of range":      "total 180\nbaseline 1\n",
		"not a number":      "total eighty\nbaseline 1\n",
		"bad regex":         "total 80\nbaseline 1\npackage 90 (\n",
		"bad package value": "total 80\nbaseline 1\npackage x /a\n",
		"unknown directive": "total 80\nbaseline 1\nminimum 3\n",
	}
	for name, input := range cases {
		if _, err := ParseConfig(strings.NewReader(input)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCheck(t *testing.T) {
	per := map[string]Counts{
		"m/core/a":        {Covered: 9, Total: 10},
		"m/core/services": {Covered: 8, Total: 10},
	}
	total := Counts{Covered: 17, Total: 20} // 85%
	rule := PackageRule{Min: 90, Pattern: regexp.MustCompile(`/services$`)}

	if f := Check(Config{Total: 80, Baseline: 85}, total, per); len(f) != 0 {
		t.Fatalf("expected no failure, got %v", f)
	}
	if f := Check(Config{Total: 90, Baseline: 0}, total, per); len(f) != 1 || !strings.Contains(f[0], "minimum") {
		t.Fatalf("total minimum: %v", f)
	}
	if f := Check(Config{Total: 0, Baseline: 85.1}, total, per); len(f) != 1 || !strings.Contains(f[0], "baseline") {
		t.Fatalf("baseline: %v", f)
	}
	f := Check(Config{Packages: []PackageRule{rule}}, total, per)
	if len(f) != 1 || !strings.Contains(f[0], "m/core/services") {
		t.Fatalf("package rule: %v", f)
	}
}

func TestEmptyCountsAreFullyCovered(t *testing.T) {
	if (Counts{}).Percent() != 100 {
		t.Fatal("an empty package must not lower coverage")
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "coverage.out")
	config := filepath.Join(dir, "coverage.txt")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(profile, sampleProfile)

	write(config, "total 50\nbaseline 50\n")
	var out bytes.Buffer
	failures, err := run(profile, config, &out)
	if err != nil || len(failures) != 0 {
		t.Fatalf("failures=%v err=%v", failures, err)
	}
	if !strings.Contains(out.String(), "50.0%  total (7/14 statements)") {
		t.Fatalf("report:\n%s", out.String())
	}

	write(config, "total 50\nbaseline 60\n")
	if failures, _ := run(profile, config, &out); len(failures) != 1 {
		t.Fatalf("expected the baseline failure, got %v", failures)
	}
	if _, err := run(filepath.Join(dir, "missing.out"), config, &out); err == nil {
		t.Fatal("expected an error for a missing profile")
	}
	if _, err := run(profile, filepath.Join(dir, "missing.txt"), &out); err == nil {
		t.Fatal("expected an error for a missing config")
	}
	write(config, "total 50\n")
	if _, err := run(profile, config, &out); err == nil {
		t.Fatal("expected an error for an invalid config")
	}
}

func TestParseProfileLeavesGeneratedFilesOut(t *testing.T) {
	profile := "mode: set\n" +
		"example.com/m/core/a/a.go:1.1,2.2 2 1\n" +
		"example.com/m/core/a/page_templ.go:1.1,2.2 50 0\n" +
		"example.com/m/core/a/props_gen.go:1.1,2.2 30 0\n"
	total, per, err := ParseProfile(strings.NewReader(profile))
	if err != nil || total != (Counts{Covered: 2, Total: 2}) || per["example.com/m/core/a"] != (Counts{Covered: 2, Total: 2}) {
		t.Errorf("%+v %+v %v", total, per, err)
	}
}
