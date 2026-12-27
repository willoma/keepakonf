// Package engine checks the live system against the expected
// configuration and reports the outcome.
package engine

import (
	"fmt"
	"io"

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

	// halt explains why apply didn't fully run a group — a group is applied
	// whole or not at all.
	halt struct {
		blocked bool
		message string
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
