package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"go.girdra.dev/girdra/internal/platform/app"
	"go.uber.org/fx"
)

// startTimeout leaves room for a data migration on a large database.
const startTimeout = 15 * time.Minute

const usage = `Usage:
  girdra-api                            start the server
  girdra-api recovery-link              print a single-use link to choose a new owner password
  girdra-api public-address             print the public address
  girdra-api public-address <address>   change the public address
`

func main() {
	if len(os.Args) > 1 {
		os.Exit(runCommand(findCommand(os.Args[1:]), os.Stdout, os.Stderr))
	}

	fx.New(app.Module, fx.StartTimeout(startTimeout)).Run()
}

type command func(ctx context.Context, out io.Writer) error

// findCommand returns nil when the arguments name no maintenance command.
func findCommand(arguments []string) command {
	switch {
	case slices.Equal(arguments, []string{"recovery-link"}):
		return app.PrintRecoveryLink
	case slices.Equal(arguments, []string{"public-address"}):
		return app.PrintPublicAddress
	case len(arguments) == 2 && arguments[0] == "public-address":
		return func(ctx context.Context, out io.Writer) error {
			return app.ChangePublicAddress(ctx, out, arguments[1])
		}
	default:
		return nil
	}
}

// runCommand runs a maintenance command and returns the exit code.
func runCommand(run command, stdout, stderr io.Writer) int {
	if run == nil {
		_, _ = fmt.Fprint(stderr, usage)

		return 2
	}

	if err := run(context.Background(), stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "Error:", err)

		return 1
	}

	return 0
}
