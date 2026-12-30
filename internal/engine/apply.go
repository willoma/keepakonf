package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/runctx"
)

// Apply applies drifted directives in run order. A group is applied
// whole or not at all: a directive that couldn't be checked blocks the
// group untouched, and an apply failure aborts the rest of the group.
// Sibling groups still apply. Mutated directives are re-checked.
func Apply(ctx *runctx.Context, run *Run) {
	for index := range run.Groups {
		if ctx.Err() != nil {
			return
		}

		applyGroup(&run.Groups[index], ctx)
	}
}

// applyGroup applies one group's drifted directives.
func applyGroup(group *GroupState, ctx *runctx.Context) {
	if message, found := blockedBy(group.Directives); found {
		group.stopped = &halt{blocked: true, message: message}

		return
	}

	for index := range group.Directives {
		current := &group.Directives[index]
		if group.stopped != nil || !isDrifted(current.Verdict) {
			continue
		}

		if err := current.Directive.Apply(ctx); err != nil {
			current.Verdict = directive.Failed{Message: err.Error()}
			group.stopped = &halt{message: err.Error()}

			continue
		}

		current.mutated = true
	}

	for index := range group.Directives {
		current := &group.Directives[index]
		if current.mutated {
			current.Verdict = current.Directive.Check(ctx)
		}
	}
}

// blockedBy returns the first Failed verdict's message when the group
// has drift that would otherwise be applied.
func blockedBy(directives []DirectiveState) (string, bool) {
	var message string

	blocked := false
	drifted := false

	for _, item := range directives {
		if failure, ok := item.Verdict.(directive.Failed); ok && !blocked {
			message = failure.Message
			blocked = true
		}

		if isDrifted(item.Verdict) {
			drifted = true
		}
	}

	if blocked && drifted {
		return message, true
	}

	return "", false
}

// isDrifted reports whether a verdict is drift.
func isDrifted(verdict directive.Verdict) bool {
	_, ok := verdict.(directive.Drifted)

	return ok
}

// PrintVerdicts prints the post-apply per-group verdict: `converged`,
// `blocked: <err>`, `aborted: <err>`, or the remaining drift and errors
// listed under the group name. Untouched groups are hidden at Normal;
// Quiet keeps only failures and halted groups, Verbose lists every
// directive plus content diffs.
func PrintVerdicts(w io.Writer, run *Run, verbosity Verbosity) {
	for _, group := range run.Groups {
		if verbosity == Quiet {
			group.writeQuietVerdict(w)

			continue
		}

		group.writeVerdict(w, verbosity)
	}
}

// writeVerdict prints a group's Normal/Verbose post-apply verdict.
func (group GroupState) writeVerdict(w io.Writer, verbosity Verbosity) {
	if !group.touched(verbosity) {
		return
	}

	//nolint:errcheck // best-effort report output — nothing left to do if it fails
	_, _ = fmt.Fprintln(w, group.verdictLine())

	for _, item := range group.Directives {
		if !show(item.Verdict, verbosity) {
			continue
		}

		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "  "+outcomeLine(item))

		if verbosity == Verbose {
			printDetail(w, item)
		}
	}
}

// writeQuietVerdict prints a group's quiet verdict — only halted groups
// and failed directives appear.
func (group GroupState) writeQuietVerdict(w io.Writer) {
	failures := group.failedDirectives()
	if group.stopped == nil && len(failures) == 0 {
		return
	}

	//nolint:errcheck // best-effort report output — nothing left to do if it fails
	_, _ = fmt.Fprintln(w, group.verdictLine())

	for _, item := range failures {
		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "  "+outcomeLine(item))
	}
}

// failedDirectives returns the group's Failed directives in declared order.
func (group GroupState) failedDirectives() []DirectiveState {
	failures := make([]DirectiveState, 0, len(group.Directives))
	for _, item := range group.Directives {
		if _, ok := item.Verdict.(directive.Failed); ok {
			failures = append(failures, item)
		}
	}

	return failures
}

// touched reports whether apply changed the group or the group has
// something to show at verbosity — untouched groups stay hidden.
func (group GroupState) touched(verbosity Verbosity) bool {
	if group.stopped != nil {
		return true
	}

	for _, item := range group.Directives {
		if item.mutated || show(item.Verdict, verbosity) {
			return true
		}
	}

	return false
}

// verdictLine is the group's post-apply verdict line.
func (group GroupState) verdictLine() string {
	if group.stopped != nil {
		if group.stopped.blocked {
			return group.Name + ": blocked: " + group.stopped.message
		}

		return group.Name + ": aborted: " + group.stopped.message
	}

	for _, item := range group.Directives {
		if !item.Verdict.Conforming() {
			return group.Name + ":"
		}
	}

	return group.Name + ": converged"
}
