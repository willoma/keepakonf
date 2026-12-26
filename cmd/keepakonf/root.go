package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/version"
)

// errDrifted signals that the system doesn't conform — the process exits
// 1 without printing an error line.
var errDrifted = errors.New("drift")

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
		RunE:              runCheckApply,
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

// runCheckApply is the bare-run entry: load the config directory, check
// every directive, report drift and exit 1 when the system doesn't
// conform. Apply lands in its own ticket — the run never mutates.
func runCheckApply(cmd *cobra.Command, _ []string) error {
	if err := unimplementedRunFlags(cmd); err != nil {
		return err
	}

	cfg, err := config.Load(cmd.ErrOrStderr())
	if err != nil {
		//nolint:wrapcheck // config errors carry their own location context
		return err
	}

	home, err := config.TargetHome()
	if err != nil {
		//nolint:wrapcheck // TargetHome errors are sentinels with full context
		return err
	}

	outcomes := engine.Check(cfg.Groups, directive.Env{Home: home})
	if engine.AllConform(outcomes) {
		cmd.Println("everything conforms")

		return nil
	}

	engine.PrintReport(cmd.OutOrStdout(), outcomes)

	return errDrifted
}

// unimplementedRunFlags rejects the run modifiers whose engines land in
// later tickets — apply (#76), group selection (#77), verbosity (#78) —
// instead of silently ignoring them.
func unimplementedRunFlags(cmd *cobra.Command) error {
	for _, name := range []string{"apply", "group", "verbose", "quiet"} {
		if cmd.Flags().Changed(name) {
			return fmt.Errorf("--%s: %w", name, errNotImplemented)
		}
	}

	return nil
}
