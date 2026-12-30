package engine

import (
	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/runctx"
)

type (
	// Run is the resolved run: every selected group and directive in run
	// order, with `when` conditions evaluated, elevation needs collected
	// and check/apply state attached.
	Run struct {
		// Verbosity selects how much of the report is printed.
		Verbosity Verbosity
		// Groups are the selected groups in run order.
		Groups []GroupState
	}

	// GroupState is one group's planned and checked directives.
	GroupState struct {
		Name       string
		Directives []DirectiveState
		// stopped is why apply didn't fully run this group, when it
		// didn't.
		stopped *halt
	}

	// DirectiveState is one directive's resolved state.
	DirectiveState struct {
		// Directive is the parsed directive.
		Directive *directive.Directive
		// Label is the one-line identity for reports — the managed path
		// for `file`.
		Label string
		// Skipped is true when a `when` condition excluded the directive.
		Skipped bool
		// Needs reports whether the directive needs elevation for its
		// check or apply.
		Needs elevate.Needs
		// Verdict is what the check found; updated by apply and re-check.
		Verdict directive.Verdict
		// mutated is true when apply changed the system — a re-check is
		// due.
		mutated bool
	}

	// halt explains why apply didn't fully run a group — a group is applied
	// whole or not at all.
	halt struct {
		blocked bool
		message string
	}
)

// BuildRun resolves the run's `when` conditions once and records each
// live directive's elevation needs. Skipped directives stay in the run so
// verbose reports keep listing them.
func BuildRun(ctx *runctx.Context, groups []*config.Group, verbosity Verbosity) *Run {
	run := &Run{Verbosity: verbosity, Groups: make([]GroupState, 0, len(groups))}

	for _, group := range groups {
		groupActive := group.When.Matches(ctx)

		groupState := GroupState{
			Name:       group.Name,
			Directives: make([]DirectiveState, 0, len(group.Directives)),
		}

		for _, item := range group.Directives {
			state := DirectiveState{Directive: item, Label: item.Describe(ctx)}

			if !groupActive || !item.When.Matches(ctx) {
				state.Skipped = true
			} else {
				state.Needs = item.Needs(ctx)
			}

			groupState.Directives = append(groupState.Directives, state)
		}

		run.Groups = append(run.Groups, groupState)
	}

	return run
}

// NeedsCheckElevation reports whether any live directive needs elevation
// to check.
func (run *Run) NeedsCheckElevation() bool {
	for _, group := range run.Groups {
		for _, item := range group.Directives {
			if item.Needs.Check {
				return true
			}
		}
	}

	return false
}

// NeedsApplyElevation reports whether any drifted directive in an
// unblocked group needs elevation to apply.
func (run *Run) NeedsApplyElevation() bool {
	for _, group := range run.Groups {
		if _, blocked := blockedBy(group.Directives); blocked {
			continue
		}

		for _, item := range group.Directives {
			if item.Needs.Apply && isDrifted(item.Verdict) {
				return true
			}
		}
	}

	return false
}
