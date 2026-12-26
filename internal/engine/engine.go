// Package engine checks the live system against the expected
// configuration and reports the outcome.
package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
)

type (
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

var _ io.WriterTo = GroupOutcome{}

// Check checks every directive in every group — errors never abort the
// survey.
func Check(groups []*config.Group, env directive.Env) []GroupOutcome {
	outcomes := make([]GroupOutcome, 0, len(groups))

	for _, group := range groups {
		outcomes = append(outcomes, GroupOutcome{
			Name:     group.Name,
			Outcomes: checkGroup(group, env),
		})
	}

	return outcomes
}

// checkGroup checks one group's directives in declared order.
func checkGroup(group *config.Group, env directive.Env) []DirectiveOutcome {
	outcomes := make([]DirectiveOutcome, 0, len(group.Directives))

	for _, item := range group.Directives {
		outcomes = append(outcomes, DirectiveOutcome{
			Label:   item.Describe(env),
			Verdict: item.Check(env),
		})
	}

	return outcomes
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

// PrintReport prints the drift report: non-conforming directives grouped
// by group in run order; conforming directives — and conforming groups —
// are hidden.
func PrintReport(w io.Writer, outcomes []GroupOutcome) {
	for _, group := range outcomes {
		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = group.WriteTo(w)
	}
}

// WriteTo writes the group's non-conforming directives under its name,
// when it has any — an io.WriterTo for PrintReport.
func (group GroupOutcome) WriteTo(w io.Writer) (int64, error) {
	var written int64

	header := false

	for _, outcome := range group.Outcomes {
		if outcome.Verdict.Conforming() {
			continue
		}

		if !header {
			n, err := fmt.Fprintln(w, group.Name+":")
			written += int64(n)

			if err != nil {
				return written, fmt.Errorf("writing group report: %w", err)
			}

			header = true
		}

		n, err := fmt.Fprintln(w, "  "+outcomeLine(outcome))
		written += int64(n)

		if err != nil {
			return written, fmt.Errorf("writing outcome report: %w", err)
		}
	}

	return written, nil
}

// outcomeLine renders one directive outcome's report line.
func outcomeLine(outcome DirectiveOutcome) string {
	return outcome.Label + ": " + outcome.Verdict.String()
}
