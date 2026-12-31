package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"girdra.dev/girdra/internal/platform/app"
	"go.uber.org/fx"
)

// startTimeout leaves room for a data migration on a large database.
const startTimeout = 15 * time.Minute

const usage = `Usage:
  girdra-api                 start the server
  girdra-api recovery-link   print a single-use link to choose a new owner password
`

func main() {
	if len(os.Args) > 1 {
		os.Exit(runCommand(os.Args[1:], os.Stdout, os.Stderr, app.PrintRecoveryLink))
	}

	fx.New(app.Module, fx.StartTimeout(startTimeout)).Run()
}

// runCommand runs a maintenance command and returns the exit code.
func runCommand(
	arguments []string,
	stdout, stderr io.Writer,
	recoveryLink func(context.Context, io.Writer) error,
) int {
	if len(arguments) != 1 || arguments[0] != "recovery-link" {
		_, _ = fmt.Fprint(stderr, usage)

		return 2
	}

	if err := recoveryLink(context.Background(), stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, "Error:", err)

		return 1
	}

	return 0
}
