// Command keepakonf applies a user-declared expected configuration to
// a personal Linux system and detects drift.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/willoma/keepakonf/internal/elevate"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}

// run is the CLI entry point. It returns the process exit code:
// 0 = clean / converged, 1 = drift or directive failures, 2 = operational error.
func run(ctx context.Context, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// The system helper's re-exec flag — internal, never in help (ADR-0002).
	if len(argv) > 0 && argv[0] == elevate.HelperArg {
		return elevate.Serve(ctx, stdin, stdout, stderr)
	}

	root := newRootCommand()
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(argv)

	if err := root.ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			return 130 // terminated by signal — 128 + SIGINT
		}

		//nolint:errcheck // best-effort write to stderr; nothing left to do
		_, _ = fmt.Fprintf(root.ErrOrStderr(), "keepakonf: %v\n", err)

		return 2
	}

	return 0
}
