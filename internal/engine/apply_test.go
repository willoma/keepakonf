package engine_test

import (
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/runctx"
)

// scriptedKind is a directive kind whose Check verdicts follow a script,
// recording applies in order.
type scriptedKind struct {
	label    string
	verdicts []directive.Verdict
	checks   int
	applies  int
	applyErr error
	log      *[]string
}

func (kind *scriptedKind) Check(*runctx.Context) directive.Verdict {
	index := min(kind.checks, len(kind.verdicts)-1)
	kind.checks++

	return kind.verdicts[index]
}

func (kind *scriptedKind) Apply(*runctx.Context) error {
	kind.applies++

	if kind.log != nil {
		*kind.log = append(*kind.log, kind.label)
	}

	return kind.applyErr
}

func (kind *scriptedKind) Describe(*runctx.Context) string { return kind.label }

func (kind *scriptedKind) Needs(*runctx.Context) elevate.Needs { return elevate.Needs{} }

// scriptedGroup builds a group of scripted directives in order.
func scriptedGroup(name string, kinds ...*scriptedKind) *config.Group {
	directives := make([]*directive.Directive, 0, len(kinds))
	for _, kind := range kinds {
		directives = append(directives, &directive.Directive{Type: "stub", Kind: kind})
	}

	return &config.Group{Name: name, Directives: directives}
}

// drift is a drifted verdict with summary.
func drift(summary string) directive.Drifted {
	return directive.Drifted{Summary: summary}
}

var _ = Describe("Applying drifted directives", func() {
	It("applies drifted directives in run order and re-checks them", func() {
		var log []string

		first := &scriptedKind{
			label:    "a",
			verdicts: []directive.Verdict{drift("missing"), directive.Conforms{}},
			log:      &log,
		}
		second := &scriptedKind{
			label:    "b",
			verdicts: []directive.Verdict{drift("content differs"), directive.Conforms{}},
			log:      &log,
		}
		third := &scriptedKind{
			label:    "c",
			verdicts: []directive.Verdict{directive.Conforms{}},
			log:      &log,
		}
		groups := []*config.Group{scriptedGroup("g", first, second, third)}

		ctx := testRunCtx()
		plan, outcomes := planFor(ctx, groups)
		engine.Apply(ctx, plan, outcomes)

		Expect(log).To(Equal([]string{"a", "b"}))
		Expect(outcomes[0].Outcomes[0].Verdict).To(Equal(directive.Conforms{}))
		Expect(outcomes[0].Outcomes[1].Verdict).To(Equal(directive.Conforms{}))
		Expect(outcomes[0].Outcomes[2].Verdict).To(Equal(directive.Conforms{}))
	})

	It("blocks a group untouched when a directive check failed", func() {
		var log []string

		failed := &scriptedKind{
			label:    "a",
			verdicts: []directive.Verdict{directive.Failed{Message: "boom"}},
		}
		drifted := &scriptedKind{
			label:    "b",
			verdicts: []directive.Verdict{drift("missing"), directive.Conforms{}},
			log:      &log,
		}
		groups := []*config.Group{scriptedGroup("g", failed, drifted)}

		ctx := testRunCtx()
		plan, outcomes := planFor(ctx, groups)
		engine.Apply(ctx, plan, outcomes)

		Expect(log).To(BeEmpty())
		Expect(drifted.applies).To(BeZero())
		Expect(outcomes[0].Outcomes[1].Verdict).To(Equal(drift("missing")))
	})

	It("aborts the rest of the group on an apply failure, still applying sibling groups", func() {
		var log []string

		failing := &scriptedKind{
			label:    "a",
			verdicts: []directive.Verdict{drift("missing")},
			applyErr: os.ErrPermission,
			log:      &log,
		}
		untouched := &scriptedKind{
			label:    "b",
			verdicts: []directive.Verdict{drift("missing")},
			log:      &log,
		}
		sibling := &scriptedKind{
			label:    "c",
			verdicts: []directive.Verdict{drift("missing"), directive.Conforms{}},
			log:      &log,
		}
		groups := []*config.Group{
			scriptedGroup("g", failing, untouched),
			scriptedGroup("s", sibling),
		}

		ctx := testRunCtx()
		plan, outcomes := planFor(ctx, groups)
		engine.Apply(ctx, plan, outcomes)

		Expect(log).To(Equal([]string{"a", "c"}))
		Expect(outcomes[0].Outcomes[0].Verdict).To(Equal(directive.Failed{Message: "permission denied"}))
		Expect(outcomes[0].Outcomes[1].Verdict).To(Equal(drift("missing")))
		Expect(outcomes[1].Outcomes[0].Verdict).To(Equal(directive.Conforms{}))
	})
})
