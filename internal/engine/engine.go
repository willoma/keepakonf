// Package engine checks the live system against the expected
// configuration and reports the outcome.
package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
)

// DirectiveOutcome is one directive's checked outcome — position-aligned
// with its group's directives.
type DirectiveOutcome struct {
	// Label is the one-line identity of the directive — the managed
	// path for `file`.
	Label string
	// Verdict is what the check found.
	Verdict directive.Verdict
}

// GroupOutcome is a group's outcomes, in the config's run order.
type GroupOutcome struct {
	Name     string
	Outcomes []DirectiveOutcome
}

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
			if !conforms(outcome.Verdict) {
				return false
			}
		}
	}

	return true
}

// conforms reports whether a verdict counts as conforming.
func conforms(verdict directive.Verdict) bool {
	switch verdict.(type) {
	case directive.Conforms, directive.Skipped:
		return true
	default:
		return false
	}
}

// nonConforming reports whether a verdict is shown at normal verbosity.
func nonConforming(verdict directive.Verdict) bool {
	switch verdict.(type) {
	case directive.Drifted, directive.Failed:
		return true
	default:
		return false
	}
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
		if !nonConforming(outcome.Verdict) {
			continue
		}

		if !header {
			reportLine(w, group.Name+":")

			header = true
		}

		reportLine(w, "  "+outcomeLine(outcome))
	}
}

// outcomeLine renders one directive outcome as its report line.
func outcomeLine(outcome DirectiveOutcome) string {
	switch verdict := outcome.Verdict.(type) {
	case directive.Drifted:
		return outcome.Label + ": " + verdict.Drift.Summary
	case directive.Failed:
		return outcome.Label + ": error: " + verdict.Message
	case directive.Conforms:
		return outcome.Label + ": conforms"
	case directive.Skipped:
		return outcome.Label + ": skipped"
	default:
		return outcome.Label + ": error: unknown verdict"
	}
}

// reportLine writes one report line — best effort.
func reportLine(w io.Writer, text string) {
	//nolint:errcheck // best-effort report output — nothing left to do if it fails
	_, _ = fmt.Fprintln(w, text)
}
