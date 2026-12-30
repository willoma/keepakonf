// Command keepakonf applies a user-declared expected configuration to
// a personal Linux system and detects drift.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/elevate/server"
)

// Process exit codes.
const (
	// exitClean means the system conforms — or converged after apply.
	exitClean = 0
	// exitDrift means drift or directive failures remain.
	exitDrift = 1
	// exitFailure means an operational error aborted the run.
	exitFailure = 2
	// exitInterrupted means the run was terminated by a signal —
	// 128 + SIGINT.
	exitInterrupted = 130
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}

// run is the CLI entry point. It returns the process exit code: exitClean
// = clean / converged, exitDrift = drift or directive failures,
// exitFailure = operational error.
func run(ctx context.Context, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// The system helper's re-exec flag — internal, never in help (ADR-0002).
	if len(argv) > 0 && argv[0] == elevate.HelperArg {
		return server.Serve(ctx, stdin, stdout, stderr)
	}

	root := newRootCommand()
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(argv)

	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			return exitInterrupted
		}

		if errors.Is(err, errDrifted) {
			return exitDrift
		}

		root.PrintErrf("keepakonf: %v\n", err)

		return exitFailure
	}

	return exitClean
}
