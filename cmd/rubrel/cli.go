package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/foundation"
)

const usage = `usage: rubrel [command]

  serve                  serve the site and the API (the default)
  admin <email> [name]   create the first administrator and print their API token
  recover <email>        print a new token for a technical administrator, and remove their passkeys,
                         password, authenticator app and recovery codes
  export-person <email>  print what the site knows of a person, as JSON
  erase-person <email> [confirm]
                         say what erasing a disabled account changes, and do it with confirm
  openapi                print the OpenAPI document of the API
  check                  check the configuration in the environment, and report every mistake
  health [ready]         ask the server running here whether it is alive (or ready), for a container health check

The configuration comes from the environment, such as RUBREL_DATABASE_URL.
`

// run reads the command line. Rubrel reads it itself, and prints its own help and errors (the output of a
// command is what scripts depend on); a command other than serve then runs as a command of the application.
func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer) error {
	name := "serve"
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if help, err := flags(name, args); help || err != nil {
		if help {
			_, err = fmt.Fprint(stdout, usage)
		}
		return err
	}
	if name == "serve" {
		if len(args) > 0 {
			return errors.New("usage: rubrel serve")
		}
		return serve(ctx, getenv)
	}
	command, ok := commands(args, getenv, stdout)[name]
	if !ok {
		return fmt.Errorf("unknown command %q: want serve, check, health, admin, recover, export-person, erase-person or openapi", name)
	}
	command.Name, command.Description = name, "rubrel "+name
	return foundation.Execute(ctx, command)
}

// commands are the commands that run once, by name, with their arguments.
func commands(args []string, getenv func(string) string, stdout io.Writer) map[string]foundation.Command {
	on := func(f func(context.Context) error) foundation.Command { return foundation.Command{Run: f} }
	return map[string]foundation.Command{
		"check":  on(func(context.Context) error { return checkCommand(args, getenv, stdout) }),
		"health": on(func(ctx context.Context) error { return probe(ctx, args, getenv) }),
		"admin":  on(func(ctx context.Context) error { return createAdmin(ctx, args, getenv, stdout) }),
		"recover": on(func(ctx context.Context) error {
			return recoverAdmin(ctx, args, getenv, stdout)
		}),
		"export-person": on(func(ctx context.Context) error { return exportPerson(ctx, args, getenv, stdout) }),
		"erase-person":  on(func(ctx context.Context) error { return erasePerson(ctx, args, getenv, stdout) }),
		"openapi":       on(func(context.Context) error { return printOpenAPI(args, stdout) }),
	}
}

// printOpenAPI is `rubrel openapi`.
func printOpenAPI(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("usage: rubrel openapi")
	}
	doc, err := humaapi.OpenAPI()
	if err == nil {
		_, err = stdout.Write(doc)
	}
	return err
}

// flags reads the command line for what starts with a dash. No command takes a flag but the one asking
// for help, and none is ever taken for an argument: an email or a name cannot start with a dash.
func flags(command string, args []string) (help bool, err error) {
	for _, arg := range append([]string{command}, args...) {
		switch {
		case arg == "-h" || arg == "--help" || arg == "-help":
			return true, nil
		case strings.HasPrefix(arg, "-"):
			err = fmt.Errorf("unknown flag %q: see rubrel --help", arg)
		}
	}
	return command == "help", err
}
