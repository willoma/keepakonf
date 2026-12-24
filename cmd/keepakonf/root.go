package main

import (
	"github.com/spf13/cobra"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/version"
)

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

// runCheckApply is the bare-run entry: load the config directory, then
// check, report and apply — the engine phases land in their own tickets.
func runCheckApply(cmd *cobra.Command, _ []string) error {
	if _, err := config.Load(cmd.ErrOrStderr()); err != nil {
		//nolint:wrapcheck // config errors carry their own location context
		return err
	}

	return notImplemented("check/apply")(cmd, nil)
}
