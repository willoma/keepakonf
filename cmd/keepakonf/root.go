package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/version"
)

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

// newRootCommand builds a fresh command tree — cobra accumulates flag
// state, so callers build one per run.
func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "keepakonf",
		Short: "Applies the expected configuration and reports drift",
		Long: `Applies the expected configuration declared in the config directory and
reports drift. Bare keepakonf checks the system, reports drift grouped by
group, and offers to apply it on a TTY.`,
		Args:              cobra.NoArgs,
		RunE:              notImplemented("check/apply"),
		Version:           version.Version,
		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	persistent := root.PersistentFlags()
	persistent.BoolP("verbose", "v", false, "Show conforming directives and content diffs")
	persistent.BoolP("quiet", "q", false, "Print errors only")
	root.MarkFlagsMutuallyExclusive("verbose", "quiet")

	// Run modifiers — local to the bare run, not inherited by subcommands.
	flags := root.Flags()
	flags.BoolP("apply", "a", false, "Apply drift without asking")
	flags.BoolP("no-apply", "n", false, "Report drift without applying or asking")
	flags.StringArrayP("group", "g", nil,
		"Scope the run to this group (case-insensitive names and patterns); may be repeated")
	root.MarkFlagsMutuallyExclusive("apply", "no-apply")

	root.AddCommand(
		newInitCommand(),
		newSyncCommand(),
		newContextCommand(),
		newPasswordlessCommand(),
	)

	return root
}

// errNotImplemented marks stubs of the CLI surface until their port
// ticket lands — always an operational error, never a silent pass.
var errNotImplemented = errors.New("not implemented in this version")

func notImplemented(name string) func(*cobra.Command, []string) error {
	return func(*cobra.Command, []string) error {
		return fmt.Errorf("%s is %w", name, errNotImplemented)
	}
}
