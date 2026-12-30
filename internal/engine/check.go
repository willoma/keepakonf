package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/runctx"
)

// Check checks every directive in the run — errors never abort the
// survey. Skipped directives are recorded as skipped without being
// checked.
func Check(ctx *runctx.Context, run *Run) {
	for groupIndex := range run.Groups {
		group := &run.Groups[groupIndex]

		for itemIndex := range group.Directives {
			item := &group.Directives[itemIndex]

			if item.Skipped {
				item.Verdict = directive.Skipped{}
			} else {
				item.Verdict = item.Directive.Check(ctx)
			}
		}
	}
}

// PrintReport prints the drift report: directives grouped by group in
// run order and filtered by verbosity — Normal hides conforming and
// skipped directives and conforming groups, Verbose lists everything
// plus content diffs, Quiet prints errors only.
func PrintReport(w io.Writer, run *Run, verbosity Verbosity) {
	for index := range run.Groups {
		run.Groups[index].writeReport(w, verbosity)
	}
}

// writeReport prints a group's shown directives under its header.
func (group GroupState) writeReport(w io.Writer, verbosity Verbosity) {
	header := false

	for _, item := range group.Directives {
		if !show(item.Verdict, verbosity) {
			continue
		}

		if !header {
			//nolint:errcheck // best-effort report output — nothing left to do if it fails
			_, _ = fmt.Fprintln(w, group.Name+":")
			header = true
		}

		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "  "+outcomeLine(item))

		if verbosity == Verbose {
			printDetail(w, item)
		}
	}
}
