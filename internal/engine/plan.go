package engine

import (
	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/runctx"
)

type (
	// Plan is the resolved run: every selected group and directive in run
	// order, with `when` conditions evaluated and elevation needs
	// collected.
	Plan struct {
		Groups []GroupPlan
	}

	// GroupPlan is one group's planned directives.
	GroupPlan struct {
		Name       string
		Directives []PlannedDirective
	}

	// PlannedDirective is one directive's resolved state.
	PlannedDirective struct {
		Directive *directive.Directive
		Label     string
		Skipped   bool
		Needs     elevate.Needs
	}
)

// BuildPlan resolves the run's `when` conditions once and records each
// live directive's elevation needs. Skipped directives stay in the plan so
// verbose reports keep listing them.
func BuildPlan(ctx *runctx.Context, groups []*config.Group) Plan {
	plan := Plan{Groups: make([]GroupPlan, 0, len(groups))}

	for _, group := range groups {
		groupActive := group.When.Matches(ctx)

		groupPlan := GroupPlan{
			Name:       group.Name,
			Directives: make([]PlannedDirective, 0, len(group.Directives)),
		}

		for _, item := range group.Directives {
			planned := PlannedDirective{Directive: item, Label: item.Describe(ctx)}

			if !groupActive || !item.When.Matches(ctx) {
				planned.Skipped = true
			} else {
				planned.Needs = item.Needs(ctx)
			}

			groupPlan.Directives = append(groupPlan.Directives, planned)
		}

		plan.Groups = append(plan.Groups, groupPlan)
	}

	return plan
}

// NeedsCheckElevation reports whether any live directive needs elevation
// to check.
func (plan Plan) NeedsCheckElevation() bool {
	for _, group := range plan.Groups {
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
func (plan Plan) NeedsApplyElevation(outcomes []GroupOutcome) bool {
	for index, group := range plan.Groups {
		if _, blocked := blockedBy(outcomes[index].Outcomes); blocked {
			continue
		}

		for directiveIndex, item := range group.Directives {
			if item.Needs.Apply && isDrifted(outcomes[index].Outcomes[directiveIndex].Verdict) {
				return true
			}
		}
	}

	return false
}
