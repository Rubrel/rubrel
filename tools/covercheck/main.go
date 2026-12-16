// Command covercheck enforces the coverage gate of docs/specs/Harness.md on a Go cover profile.
//
// The thresholds live in harness/coverage.txt (protected zone):
//
//	total 80                              # minimum statement coverage of the whole module, in percent
//	baseline 100.0                        # coverage may never fall below this ratchet
//	package 90 /(services?|permissions?)$ # minimum for every package whose import path matches the regex
//
// Usage: go run ./tools/covercheck -profile coverage.out -config harness/coverage.txt
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Config holds the thresholds read from harness/coverage.txt.
type Config struct {
	Total    float64
	Baseline float64
	Packages []PackageRule
}

// PackageRule sets a minimum coverage for the packages whose import path matches Pattern.
type PackageRule struct {
	Min     float64
	Pattern *regexp.Regexp
}

// Counts accumulates covered and total statements.
type Counts struct {
	Covered, Total int
}

// Percent returns the coverage in percent; an empty set counts as fully covered.
func (c Counts) Percent() float64 {
	if c.Total == 0 {
		return 100
	}
	return 100 * float64(c.Covered) / float64(c.Total)
}

func main() {
	profilePath := flag.String("profile", "coverage.out", "Go cover profile (go test -coverprofile)")
	configPath := flag.String("config", "harness/coverage.txt", "coverage thresholds")
	flag.Parse()

	failures, err := run(*profilePath, *configPath, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "::error::covercheck: %v\n", err)
		os.Exit(2)
	}
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Fprintf(os.Stderr, "::error::%s\n", f)
		}
		os.Exit(1)
	}
}

func run(profilePath, configPath string, out io.Writer) ([]string, error) {
	// Paths come from the command line of the developer or CI, not from untrusted input.
	cfgFile, err := os.Open(filepath.Clean(configPath))
	if err != nil {
		return nil, err
	}
	defer func() { _ = cfgFile.Close() }()
	cfg, err := ParseConfig(cfgFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", configPath, err)
	}

	profFile, err := os.Open(filepath.Clean(profilePath))
	if err != nil {
		return nil, err
	}
	defer func() { _ = profFile.Close() }()
	total, perPackage, err := ParseProfile(profFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", profilePath, err)
	}

	report(out, total, perPackage)
	return Check(cfg, total, perPackage), nil
}

// ParseConfig reads the threshold file. Blank lines and # comments are ignored.
func ParseConfig(r io.Reader) (Config, error) {
	var cfg Config
	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	for line := 1; scanner.Scan(); line++ {
		fields := strings.Fields(stripComment(scanner.Text()))
		if len(fields) == 0 {
			continue
		}
		if err := applyDirective(&cfg, seen, fields); err != nil {
			return Config{}, fmt.Errorf("line %d: %w", line, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return Config{}, err
	}
	if !seen["total"] || !seen["baseline"] {
		return Config{}, errors.New(`"total" and "baseline" are required`)
	}
	return cfg, nil
}

func stripComment(s string) string {
	if i := strings.Index(s, "#"); i >= 0 {
		return s[:i]
	}
	return s
}

func applyDirective(cfg *Config, seen map[string]bool, fields []string) error {
	key := fields[0]
	switch {
	case (key == "total" || key == "baseline") && len(fields) == 2:
		if seen[key] {
			return fmt.Errorf("%q set twice", key)
		}
		value, err := parsePercent(fields[1])
		if err != nil {
			return err
		}
		seen[key] = true
		if key == "total" {
			cfg.Total = value
		} else {
			cfg.Baseline = value
		}
		return nil
	case key == "package" && len(fields) == 3:
		value, err := parsePercent(fields[1])
		if err != nil {
			return err
		}
		pattern, err := regexp.Compile(fields[2])
		if err != nil {
			return err
		}
		cfg.Packages = append(cfg.Packages, PackageRule{Min: value, Pattern: pattern})
		return nil
	}
	return fmt.Errorf("unknown directive %q", strings.Join(fields, " "))
}

func parsePercent(s string) (float64, error) {
	value, err := strconv.ParseFloat(s, 64)
	if err != nil || value < 0 || value > 100 {
		return 0, fmt.Errorf("invalid percentage %q", s)
	}
	return value, nil
}

// isGenerated reports a file written by a code generator: templ's *_templ.go and our *_gen.go. Nobody
// edits them, and most of their statements are error branches no test can reach, so counting them
// would measure the generator, not the code.
func isGenerated(file string) bool {
	base := path.Base(file)
	return strings.HasSuffix(base, "_templ.go") || strings.HasSuffix(base, "_gen.go")
}

// skipLine reports a profile line that counts nothing: a blank line, the mode line, a generated file.
func skipLine(line int, text string) bool {
	if text == "" || (line == 1 && strings.HasPrefix(text, "mode:")) {
		return true
	}
	file, _, _ := strings.Cut(text, ":")
	return isGenerated(file)
}

// ParseProfile sums statements per package, leaving generated files out. A block listed several times
// (one entry per test binary) counts once, as covered if any entry covered it.
func ParseProfile(r io.Reader) (Counts, map[string]Counts, error) {
	type block struct {
		pkg     string
		stmts   int
		covered bool
	}
	blocks := map[string]*block{}
	scanner := bufio.NewScanner(r)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if skipLine(line, text) {
			continue
		}
		id, stmts, count, err := parseProfileLine(text)
		if err != nil {
			return Counts{}, nil, fmt.Errorf("line %d: %w", line, err)
		}
		b, ok := blocks[id]
		if !ok {
			file := id[:strings.LastIndex(id, ":")]
			b = &block{pkg: path.Dir(file), stmts: stmts}
			blocks[id] = b
		}
		b.covered = b.covered || count > 0
	}
	if err := scanner.Err(); err != nil {
		return Counts{}, nil, err
	}

	var total Counts
	perPackage := map[string]Counts{}
	for _, b := range blocks {
		c := perPackage[b.pkg]
		c.Total += b.stmts
		total.Total += b.stmts
		if b.covered {
			c.Covered += b.stmts
			total.Covered += b.stmts
		}
		perPackage[b.pkg] = c
	}
	return total, perPackage, nil
}

// parseProfileLine splits "file.go:1.2,3.4 stmts count" into the block id, statements and count.
func parseProfileLine(text string) (string, int, int, error) {
	fields := strings.Fields(text)
	if len(fields) != 3 || !strings.Contains(fields[0], ":") {
		return "", 0, 0, fmt.Errorf("malformed entry %q", text)
	}
	stmts, err := strconv.Atoi(fields[1])
	if err != nil {
		return "", 0, 0, fmt.Errorf("malformed statement count in %q", text)
	}
	count, err := strconv.Atoi(fields[2])
	if err != nil {
		return "", 0, 0, fmt.Errorf("malformed hit count in %q", text)
	}
	return fields[0], stmts, count, nil
}

// Check returns one message per threshold that the measured coverage misses. Percentages are compared
// at one decimal, the precision they are reported and recorded with.
func Check(cfg Config, total Counts, perPackage map[string]Counts) []string {
	var failures []string
	got := round1(total.Percent())
	if got < cfg.Total {
		failures = append(failures, fmt.Sprintf("total coverage %.1f%% is below the %.1f%% minimum", got, cfg.Total))
	}
	if got < cfg.Baseline {
		failures = append(failures, fmt.Sprintf(
			"total coverage %.1f%% fell below the %.1f%% baseline: coverage never decreases (harness/coverage.txt)",
			got, cfg.Baseline))
	}
	for _, pkg := range sortedKeys(perPackage) {
		pct := round1(perPackage[pkg].Percent())
		for _, rule := range cfg.Packages {
			if rule.Pattern.MatchString(pkg) && pct < rule.Min {
				failures = append(failures, fmt.Sprintf("%s: coverage %.1f%% is below the %.1f%% minimum for %s",
					pkg, pct, rule.Min, rule.Pattern))
			}
		}
	}
	return failures
}

func report(out io.Writer, total Counts, perPackage map[string]Counts) {
	for _, pkg := range sortedKeys(perPackage) {
		_, _ = fmt.Fprintf(out, "%6.1f%%  %s\n", round1(perPackage[pkg].Percent()), pkg)
	}
	_, _ = fmt.Fprintf(out, "%6.1f%%  total (%d/%d statements)\n", round1(total.Percent()), total.Covered, total.Total)
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func sortedKeys(m map[string]Counts) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
