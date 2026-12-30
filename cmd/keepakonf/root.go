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
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/runctx"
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
	apply, _ := cmd.Flags().GetBool("apply")
	noApply, _ := cmd.Flags().GetBool("no-apply")
	patterns, _ := cmd.Flags().GetStringArray("group")

	verbosity := runVerbosity(cmd)

	ctx, err := runctx.New(cmd.Context(), stdinIsTerminal(cmd.InOrStdin()))
	if err != nil {
		//nolint:wrapcheck // ErrNoTargetHome is a sentinel with full context
		return err
	}

	cfg, err := config.LoadFrom(ctx, cmd.ErrOrStderr())
	if err != nil {
		//nolint:wrapcheck // config errors carry their own location context
		return err
	}

	groups, err := cfg.Select(patterns)
	if err != nil {
		//nolint:wrapcheck // config errors carry their own location context
		return err
	}

	plan := engine.BuildPlan(ctx, groups)
	needsCheck := plan.NeedsCheckElevation()

	if needsCheck {
		ctx.System.Start(ctx)
	}

	defer ctx.System.Close()

	outcomes := engine.Check(ctx, plan)

	if err := ctx.Err(); err != nil {
		//nolint:wrapcheck // cancellation propagates to main's context.Canceled check
		return err
	}

	if engine.AllConform(outcomes) {
		reportConformance(cmd, outcomes, verbosity)

		return nil
	}

	engine.PrintReport(cmd.OutOrStdout(), outcomes, verbosity)

	if !shouldApply(cmd, apply, noApply) {
		return errDrifted
	}

	return applyDrift(cmd, ctx, plan, outcomes, verbosity, needsCheck)
}

// shouldApply decides whether the run applies drift: --apply always does,
// --no-apply or a non-TTY never does, and a TTY asks.
func shouldApply(cmd *cobra.Command, apply, noApply bool) bool {
	if apply {
		return true
	}

	if noApply || !stdinIsTerminal(cmd.InOrStdin()) {
		return false
	}

	return promptApply(cmd)
}

// applyDrift elevates when needed, applies the plan and reports the
// post-apply verdict.
func applyDrift(
	cmd *cobra.Command,
	ctx *runctx.Context,
	plan engine.Plan,
	outcomes []engine.GroupOutcome,
	verbosity engine.Verbosity,
	needsCheck bool,
) error {
	if !needsCheck && plan.NeedsApplyElevation(outcomes) {
		ctx.System.Start(ctx)
	}

	engine.Apply(ctx, plan, outcomes)

	if err := ctx.Err(); err != nil {
		//nolint:wrapcheck // cancellation propagates to main's context.Canceled check
		return err
	}

	engine.PrintVerdicts(cmd.OutOrStdout(), outcomes, verbosity)

	if engine.AllConform(outcomes) {
		return nil
	}

	return errDrifted
}

// runVerbosity maps the -v/-q flags to the report verbosity.
func runVerbosity(cmd *cobra.Command) engine.Verbosity {
	verbose, _ := cmd.Flags().GetBool("verbose")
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
		// Termios needs an fd; non-file readers are never terminals.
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
