// Command stylesgen checks a theme's styles.json and writes its generated stylesheet (ADR 0043):
// the same Load and Generate the server runs when a theme registers, so that a theme author sees
// errors and the CSS without starting a site.
//
//	go run ./tools/stylesgen -theme themes/demo
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rubrel/rubrel/core/blocks/schemas"
	"github.com/rubrel/rubrel/core/styles"
)

//go:generate go run . -theme ../../themes/demo

func main() { os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }

// cli runs the command and returns its exit status, printing any error.
func cli(args []string, out, errOut io.Writer) int {
	if err := run(args, out); err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 1
	}
	return 0
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("stylesgen", flag.ContinueOnError)
	flags.SetOutput(out)
	theme := flags.String("theme", "", "theme folder holding styles.json and blocks/")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *theme == "" {
		return fmt.Errorf("stylesgen: -theme is required")
	}
	blocks := map[string]styles.Supports{}
	if err := styles.ReadBlocks(schemas.FS, ".", blocks); err != nil {
		return err
	}
	themeFS := os.DirFS(*theme)
	if err := styles.ReadBlocks(themeFS, "blocks", blocks); err != nil {
		return err
	}
	config, err := styles.Load(themeFS, "styles.json", blocks)
	if err != nil {
		return err
	}
	sheet := styles.Generate(config)
	dir := filepath.Join(*theme, "generated")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "styles.css"), sheet.CSS, 0o600); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s: %d bytes, served as %s\n", filepath.Join(dir, "styles.css"), len(sheet.CSS), sheet.Name)
	return err
}
