package engine_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/runctx"
)

// needsDirective builds a stub directive with elevation needs.
func needsDirective(
	label string,
	verdict directive.Verdict,
	needs elevate.Needs,
) *directive.Directive {
	return &directive.Directive{
		Type: "stub",
		Kind: stubKind{label: label, verdict: verdict, needs: needs},
	}
}

var _ = Describe("Building the run plan", func() {
	ctx := runctx.WithVars(
		context.Background(), "", "",
		map[string]string{"hostname": "desk"},
	)

	It("resolves when conditions once and keeps skipped directives", func() {
		skippedGroupDirective := needsDirective(
			"sg", directive.Conforms{}, elevate.Needs{Check: true, Apply: true},
		)
		active := needsDirective(
			"a", directive.Conforms{}, elevate.Needs{Apply: true},
		)
		skippedDirective := needsDirective(
			"sd", directive.Conforms{}, elevate.Needs{Check: true, Apply: true},
		)
		skippedDirective.When = cond("{hostname: other}")

		groups := []*config.Group{
			{
				Name:       "off",
				When:       cond("{hostname: other}"),
				Directives: []*directive.Directive{skippedGroupDirective},
			},
			{
				Name:       "on",
				Directives: []*directive.Directive{active, skippedDirective},
			},
		}

		plan := engine.BuildPlan(ctx, groups)

		Expect(plan.Groups).To(Equal([]engine.GroupPlan{
			{
				Name: "off",
				Directives: []engine.PlannedDirective{{
					Directive: skippedGroupDirective,
					Label:     "sg",
					Skipped:   true,
				}},
			},
			{
				Name: "on",
				Directives: []engine.PlannedDirective{
					{
						Directive: active,
						Label:     "a",
						Needs:     elevate.Needs{Apply: true},
					},
					{
						Directive: skippedDirective,
						Label:     "sd",
						Skipped:   true,
					},
				},
			},
		}))
		Expect(plan.NeedsCheckElevation()).To(BeFalse())
	})

	It("reports check elevation only for live directives that need it", func() {
		skipped := needsDirective(
			"skipped", directive.Conforms{}, elevate.Needs{Check: true},
		)
		skipped.When = cond("{hostname: other}")

		plan := engine.BuildPlan(ctx, []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				skipped,
				needsDirective("live", directive.Conforms{}, elevate.Needs{Check: true}),
			},
		}})

		Expect(plan.NeedsCheckElevation()).To(BeTrue())
	})

	It("reports apply elevation for drifted directives in unblocked groups", func() {
		groups := []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				needsDirective("user", drift("missing"), elevate.Needs{}),
				needsDirective("system", drift("missing"), elevate.Needs{Apply: true}),
			},
		}}

		plan, outcomes := planFor(ctx, groups)

		Expect(plan.NeedsApplyElevation(outcomes)).To(BeTrue())
	})

	It("ignores conforming directives for apply elevation", func() {
		groups := []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				needsDirective("system", directive.Conforms{}, elevate.Needs{Apply: true}),
			},
		}}

		plan, outcomes := planFor(ctx, groups)

		Expect(plan.NeedsApplyElevation(outcomes)).To(BeFalse())
	})

	It("ignores blocked groups for apply elevation", func() {
		groups := []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				needsDirective("failed", directive.Failed{Message: "boom"}, elevate.Needs{}),
				needsDirective("system", drift("missing"), elevate.Needs{Apply: true}),
			},
		}}

		plan, outcomes := planFor(ctx, groups)

		Expect(plan.NeedsApplyElevation(outcomes)).To(BeFalse())
	})
})
