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
	}

	// GroupOutcome is a group's outcomes, in the config's run order.
	GroupOutcome struct {
		Name     string
		Outcomes []DirectiveOutcome
	}
)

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
		printGroupReport(w, group)
	}
}

// printGroupReport prints one group's non-conforming directives under
// its name, when it has any.
func printGroupReport(w io.Writer, group GroupOutcome) {
	header := false

	for _, outcome := range group.Outcomes {
		if outcome.Verdict.Conforming() {
			continue
		}

		if !header {
			reportLine(w, group.Name+":")

			header = true
		}

		reportLine(w, "  "+outcome.Label+": "+outcome.Verdict.String())
	}
}

// reportLine writes one report line — best effort.
func reportLine(w io.Writer, text string) {
	//nolint:errcheck // best-effort report output — nothing left to do if it fails
	_, _ = fmt.Fprintln(w, text)
}
