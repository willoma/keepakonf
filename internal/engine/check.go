package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/contextvars"
	"github.com/willoma/keepakonf/internal/directive"
)

// Check checks every directive in every group — errors never abort the
// survey. `when`-conditioned groups and directives are skipped without
// being checked: the group's `when` and each directive's `when` conjoin.
func Check(ctx *contextvars.Context, groups []*config.Group, env directive.Env) []GroupOutcome {
	outcomes := make([]GroupOutcome, 0, len(groups))

	for _, group := range groups {
		outcomes = append(outcomes, GroupOutcome{
			Name:     group.Name,
			Outcomes: checkGroup(ctx, group, env),
		})
	}

	return outcomes
}

// checkGroup checks one group's directives in declared order.
func checkGroup(ctx *contextvars.Context, group *config.Group, env directive.Env) []DirectiveOutcome {
	groupActive := group.When.Matches(ctx)
	outcomes := make([]DirectiveOutcome, 0, len(group.Directives))

	for _, item := range group.Directives {
		outcomes = append(outcomes, checkDirective(ctx, item, groupActive, env))
	}

	return outcomes
}

// checkDirective checks one directive unless its own or its group's
// `when` condition excludes it — a skipped directive is never checked.
func checkDirective(
	ctx *contextvars.Context,
	item *directive.Directive,
	groupActive bool,
	env directive.Env,
) DirectiveOutcome {
	outcome := DirectiveOutcome{Label: item.Describe(env)}

	if !groupActive || !item.When.Matches(ctx) {
		outcome.Verdict = directive.Skipped{}

		return outcome
	}

	outcome.Verdict = item.Check(env)

	return outcome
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
