package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/runctx"
)

// Check checks every directive in the plan — errors never abort the
// survey. Skipped directives are recorded as skipped without being
// checked.
func Check(ctx *runctx.Context, plan Plan) []GroupOutcome {
	outcomes := make([]GroupOutcome, 0, len(plan.Groups))

	for _, group := range plan.Groups {
		groupOutcomes := make([]DirectiveOutcome, 0, len(group.Directives))

		for _, item := range group.Directives {
			outcome := DirectiveOutcome{Label: item.Label}
			if item.Skipped {
				outcome.Verdict = directive.Skipped{}
			} else {
				outcome.Verdict = item.Directive.Check(ctx)
			}

			groupOutcomes = append(groupOutcomes, outcome)
		}

		outcomes = append(outcomes, GroupOutcome{Name: group.Name, Outcomes: groupOutcomes})
	}

	return outcomes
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
