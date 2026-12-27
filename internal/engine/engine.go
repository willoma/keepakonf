// Package engine checks the live system against the expected
// configuration and reports the outcome.
package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/contextvars"
	"github.com/willoma/keepakonf/internal/directive"
)

type (
	// Verbosity selects how much of the outcome report is printed.
	Verbosity int

	// DirectiveOutcome is one directive's checked outcome — position-aligned
	// with its group's directives.
	DirectiveOutcome struct {
		// Label is the one-line identity of the directive — the managed
		// path for `file`.
		Label string
		// Verdict is what the check found.
		Verdict directive.Verdict
		// mutated is true when apply changed the system — a re-check is
		// due.
		mutated bool
	}

	// GroupOutcome is a group's outcomes, in the config's run order.
	GroupOutcome struct {
		Name     string
		Outcomes []DirectiveOutcome
		// stopped is why apply didn't fully run this group, when it
		// didn't.
		stopped *halt
	}
)

const (
	// Normal hides conforming and skipped directives.
	Normal Verbosity = iota
	// Quiet prints failed directives and halted groups only.
	Quiet
	// Verbose lists every directive, including conforming and skipped
	// ones, plus content diffs for drift.
	Verbose
)

// Check checks every directive in every group — errors never abort the
// survey. `when`-conditioned groups and directives are skipped without
// being checked: the group's `when` and each directive's `when` conjoin.
func Check(groups []*config.Group, env directive.Env, ctx *contextvars.Context) []GroupOutcome {
	outcomes := make([]GroupOutcome, 0, len(groups))

	for _, group := range groups {
		outcomes = append(outcomes, GroupOutcome{
			Name:     group.Name,
			Outcomes: checkGroup(group, env, ctx),
		})
	}

	return outcomes
}

// checkGroup checks one group's directives in declared order.
func checkGroup(group *config.Group, env directive.Env, ctx *contextvars.Context) []DirectiveOutcome {
	groupActive := group.When.Matches(ctx)
	outcomes := make([]DirectiveOutcome, 0, len(group.Directives))

	for _, item := range group.Directives {
		outcomes = append(outcomes, checkDirective(item, groupActive, env, ctx))
	}

	return outcomes
}

// checkDirective checks one directive unless its own or its group's
// `when` condition excludes it — a skipped directive is never checked.
func checkDirective(
	item *directive.Directive,
	groupActive bool,
	env directive.Env,
	ctx *contextvars.Context,
) DirectiveOutcome {
	outcome := DirectiveOutcome{Label: item.Describe(env)}

	if !groupActive || !item.When.Matches(ctx) {
		outcome.Verdict = directive.Skipped{}

		return outcome
	}

	outcome.Verdict = item.Check(env)

	return outcome
}

// AllConform reports whether every directive in every group conforms.
func AllConform(outcomes []GroupOutcome) bool {
	for _, group := range outcomes {
		for _, outcome := range group.Outcomes {
			if !outcome.Verdict.Conforming() {
				return false
			}
		}
	}

	return true
}

// PrintReport prints the drift report: directives grouped by group in
// run order and filtered by verbosity — Normal hides conforming and
// skipped directives and conforming groups, Verbose lists everything
// plus content diffs, Quiet prints errors only.
func PrintReport(w io.Writer, outcomes []GroupOutcome, verbosity Verbosity) {
	for _, group := range outcomes {
		group.writeReport(w, verbosity)
	}
}

// writeReport prints a group's shown outcomes under its header.
func (group GroupOutcome) writeReport(w io.Writer, verbosity Verbosity) {
	header := false

	for _, outcome := range group.Outcomes {
		if !show(outcome.Verdict, verbosity) {
			continue
		}

		if !header {
			//nolint:errcheck // best-effort report output — nothing left to do if it fails
			_, _ = fmt.Fprintln(w, group.Name+":")
			header = true
		}

		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "  "+outcomeLine(outcome))

		if verbosity == Verbose {
			printDetail(w, outcome)
		}
	}
}

// show reports whether a verdict appears in the report at verbosity.
func show(verdict directive.Verdict, verbosity Verbosity) bool {
	if verbosity == Quiet {
		_, failed := verdict.(directive.Failed)

		return failed
	}

	if verbosity == Verbose {
		return true
	}

	return !verdict.Conforming()
}

// printDetail prints the unified diff for drift that carries expected
// content — the verbose report's detail lines.
func printDetail(w io.Writer, outcome DirectiveOutcome) {
	drift, ok := outcome.Verdict.(directive.Drifted)
	if !ok || drift.Expected == nil {
		return
	}

	live := ""
	if drift.Live != nil {
		live = *drift.Live
	}

	for _, line := range unifiedDiff(live, *drift.Expected) {
		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "    "+line)
	}
}

// outcomeLine renders one directive outcome's report line.
func outcomeLine(outcome DirectiveOutcome) string {
	return outcome.Label + ": " + outcome.Verdict.String()
}
