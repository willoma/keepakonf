package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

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
// every directive, report drift, and apply when asked or confirmed on a
// TTY. Exit 0 only when everything conforms on re-check.
func runCheckApply(cmd *cobra.Command, _ []string) error {
	//nolint:errcheck // registered flag is always a bool
	apply, _ := cmd.Flags().GetBool("apply")
	//nolint:errcheck // registered flag is always a bool
	noApply, _ := cmd.Flags().GetBool("no-apply")
	//nolint:errcheck // registered flag is always a []string
	patterns, _ := cmd.Flags().GetStringArray("group")

	verbosity := runVerbosity(cmd)

	cfg, err := config.Load(cmd.ErrOrStderr())
	if err != nil {
		//nolint:wrapcheck // config errors carry their own location context
		return err
	}

	groups, err := cfg.Select(patterns)
	if err != nil {
		//nolint:wrapcheck // config errors carry their own location context
		return err
	}

	home, err := config.TargetHome()
	if err != nil {
		//nolint:wrapcheck // TargetHome errors are sentinels with full context
		return err
	}

	env := directive.Env{Home: home}
	outcomes := engine.Check(groups, env)

	if engine.AllConform(outcomes) {
		reportConformance(cmd, outcomes, verbosity)

		return nil
	}

	engine.PrintReport(cmd.OutOrStdout(), outcomes, verbosity)

	doApply := apply
	if !doApply && !noApply && stdinIsTerminal(cmd.InOrStdin()) {
		doApply = promptApply(cmd)
	}

	if !doApply {
		return errDrifted
	}

	engine.Apply(groups, env, outcomes)
	engine.PrintVerdicts(cmd.OutOrStdout(), outcomes, verbosity)

	if engine.AllConform(outcomes) {
		return nil
	}

	return errDrifted
}

// runVerbosity maps the -v/-q flags to the report verbosity.
func runVerbosity(cmd *cobra.Command) engine.Verbosity {
	//nolint:errcheck // registered flag is always a bool
	verbose, _ := cmd.Flags().GetBool("verbose")
	//nolint:errcheck // registered flag is always a bool
	quiet, _ := cmd.Flags().GetBool("quiet")

	switch {
	case verbose:
		return engine.Verbose
	case quiet:
		return engine.Quiet
	default:
		return engine.Normal
	}
}

// reportConformance prints an all-conform run: the verbose report lists
// conforming directives, Normal prints the one-line summary and Quiet
// prints nothing.
func reportConformance(cmd *cobra.Command, outcomes []engine.GroupOutcome, verbosity engine.Verbosity) {
	if verbosity == engine.Verbose {
		engine.PrintReport(cmd.OutOrStdout(), outcomes, verbosity)

		return
	}

	if verbosity != engine.Quiet {
		cmd.Println("everything conforms")
	}
}

// stdinIsTerminal reports whether the command's input is an interactive
// terminal — a char device alone isn't enough, /dev/null is one too.
func stdinIsTerminal(stdin io.Reader) bool {
	file, ok := stdin.(*os.File)
	if !ok {
		return false
	}

	fd := int(file.Fd())
	_, err := unix.IoctlGetTermios(fd, unix.TCGETS)

	return err == nil
}

// promptApply asks on stderr and accepts only `y`/`yes`.
func promptApply(cmd *cobra.Command) bool {
	if _, err := fmt.Fprint(cmd.ErrOrStderr(), "Apply? [y/N] "); err != nil {
		return false
	}

	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}

	answer := strings.ToLower(strings.TrimSpace(line))

	return answer == "y" || answer == "yes"
}
