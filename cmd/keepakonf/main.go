// Command keepakonf applies a user-declared expected configuration to
// a personal Linux system and detects drift.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/willoma/keepakonf/internal/elevate"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the CLI entry point. It returns the process exit code:
// 0 = clean / converged, 1 = drift or directive failures, 2 = operational error.
func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// The system helper's re-exec flag — internal, never in help (ADR-0002).
	if len(argv) > 0 && argv[0] == elevate.HelperArg {
		return elevate.Serve(stdin, stdout, stderr)
	}

	root := newRootCommand()
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(argv)

	if err := root.Execute(); err != nil {
		//nolint:errcheck // best-effort write to stderr; nothing left to do
		_, _ = fmt.Fprintf(root.ErrOrStderr(), "keepakonf: %v\n", err)

		return 2
	}

	return 0
}
