package engine

import (
	"fmt"
	"io"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
)

// halt explains why apply didn't fully run a group — a group is applied
// whole or not at all.
type halt struct {
	blocked bool
	message string
}

// Apply applies drifted directives in run order. A group is applied
// whole or not at all: a directive that couldn't be checked blocks the
// group untouched, and an apply failure aborts the rest of the group.
// Sibling groups still apply. Mutated directives are re-checked.
func Apply(groups []*config.Group, env directive.Env, outcomes []GroupOutcome) {
	for index, group := range groups {
		applyGroup(group, env, &outcomes[index])
	}
}

// applyGroup applies one group's drifted directives.
func applyGroup(group *config.Group, env directive.Env, outcome *GroupOutcome) {
	if message, found := blockedBy(outcome.Outcomes); found {
		outcome.stopped = &halt{blocked: true, message: message}

		return
	}

	for index := range outcome.Outcomes {
		current := &outcome.Outcomes[index]
		if outcome.stopped != nil || !isDrifted(current.Verdict) {
			continue
		}

		if err := group.Directives[index].Apply(env); err != nil {
			current.Verdict = directive.Failed{Message: err.Error()}
			outcome.stopped = &halt{message: err.Error()}

			continue
		}

		current.mutated = true
	}

	for index := range outcome.Outcomes {
		current := &outcome.Outcomes[index]
		if current.mutated {
			current.Verdict = group.Directives[index].Check(env)
		}
	}
}

// blockedBy returns the first Failed verdict's message when the group
// has drift that would otherwise be applied.
func blockedBy(outcomes []DirectiveOutcome) (string, bool) {
	var message string

	blocked := false
	drifted := false

	for _, outcome := range outcomes {
		if failure, ok := outcome.Verdict.(directive.Failed); ok && !blocked {
			message = failure.Message
			blocked = true
		}

		if isDrifted(outcome.Verdict) {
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
func PrintVerdicts(w io.Writer, outcomes []GroupOutcome, verbosity Verbosity) {
	for _, group := range outcomes {
		if verbosity == Quiet {
			group.writeQuietVerdict(w)

			continue
		}

		group.writeVerdict(w, verbosity)
	}
}

// writeVerdict prints a group's Normal/Verbose post-apply verdict.
func (group GroupOutcome) writeVerdict(w io.Writer, verbosity Verbosity) {
	if !group.touched(verbosity) {
		return
	}

	//nolint:errcheck // best-effort report output — nothing left to do if it fails
	_, _ = fmt.Fprintln(w, group.verdictLine())

	for _, outcome := range group.Outcomes {
		if !show(outcome.Verdict, verbosity) {
			continue
		}

		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "  "+outcomeLine(outcome))

		if verbosity == Verbose {
			printDetail(w, outcome)
		}
	}
}

// writeQuietVerdict prints a group's quiet verdict — only halted groups
// and failed directives appear.
func (group GroupOutcome) writeQuietVerdict(w io.Writer) {
	failures := group.failedOutcomes()
	if group.stopped == nil && len(failures) == 0 {
		return
	}

	//nolint:errcheck // best-effort report output — nothing left to do if it fails
	_, _ = fmt.Fprintln(w, group.verdictLine())

	for _, outcome := range failures {
		//nolint:errcheck // best-effort report output — nothing left to do if it fails
		_, _ = fmt.Fprintln(w, "  "+outcomeLine(outcome))
	}
}

// failedOutcomes returns the group's Failed outcomes in declared order.
func (group GroupOutcome) failedOutcomes() []DirectiveOutcome {
	failures := make([]DirectiveOutcome, 0, len(group.Outcomes))
	for _, outcome := range group.Outcomes {
		if _, ok := outcome.Verdict.(directive.Failed); ok {
			failures = append(failures, outcome)
		}
	}

	return failures
}

// touched reports whether apply changed the group or the group has
// something to show at verbosity — untouched groups stay hidden.
func (group GroupOutcome) touched(verbosity Verbosity) bool {
	if group.stopped != nil {
		return true
	}

	for _, outcome := range group.Outcomes {
		if outcome.mutated || show(outcome.Verdict, verbosity) {
			return true
		}
	}

	return false
}

// verdictLine is the group's post-apply verdict line.
func (group GroupOutcome) verdictLine() string {
	if group.stopped != nil {
		if group.stopped.blocked {
			return group.Name + ": blocked: " + group.stopped.message
		}

		return group.Name + ": aborted: " + group.stopped.message
	}

	for _, outcome := range group.Outcomes {
		if !outcome.Verdict.Conforming() {
			return group.Name + ":"
		}
	}

	return group.Name + ": converged"
}
