package foundation

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// Command is a command that runs once and ends, such as `rubrel admin`. Its arguments are bound into Run by
// the caller, which has read and checked the command line: the framework is given the name alone, so it
// parses no flag, prints no help of its own and offers none of its built-in commands.
type Command struct {
	Name        string
	Description string
	Run         func(context.Context) error
}

// Execute runs the command on an application of its own, which serves nothing and traces nothing (a span
// would record the text of an error, which may name an email). The command writes its output to the writer
// it was given: what the framework's console says goes to the logs. The command's error is returned as it
// is, for the caller to report once: the framework is not told of it, or it would log it as well.
func Execute(ctx context.Context, command Command) error {
	var failed error
	options := (&App{}).options(Config{})
	options.Commands = []laravel.Command{oneShot{command: command, failed: &failed}}
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	out := logWriter{}
	err = app.Call(ctx, console.New(nil, out, out), command.Name)
	if failed != nil {
		err = failed
	}
	if closing := app.Close(); err == nil {
		err = closing
	}
	return err
}

type oneShot struct {
	command Command
	failed  *error
}

func (o oneShot) Name() string { return o.command.Name }

func (o oneShot) Description() string { return o.command.Description }

func (o oneShot) Run(ctx context.Context, _ *console.Console) error {
	*o.failed = o.command.Run(ctx)
	return nil
}
