// Package engine checks the live system against the expected
// configuration and reports the outcome.
package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/directive"
)

// Verbosity selects how much of the outcome report is printed.
type Verbosity int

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
func AllConform(run *Run) bool {
	for _, group := range run.Groups {
		for _, item := range group.Directives {
			if !item.Verdict.Conforming() {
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
func printDetail(w io.Writer, item DirectiveState) {
	drift, ok := item.Verdict.(directive.Drifted)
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
func outcomeLine(item DirectiveState) string {
	return item.Label + ": " + item.Verdict.String()
}
