package engine_test

import (
	"bytes"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/engine"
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

func (kind *scriptedKind) Check(directive.Env) directive.Verdict {
	index := min(kind.checks, len(kind.verdicts)-1)
	kind.checks++

	return kind.verdicts[index]
}

func (kind *scriptedKind) Apply(directive.Env) error {
	kind.applies++

	if kind.log != nil {
		*kind.log = append(*kind.log, kind.label)
	}

	return kind.applyErr
}

func (kind *scriptedKind) Describe(directive.Env) string { return kind.label }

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

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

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

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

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

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		Expect(log).To(Equal([]string{"a", "c"}))
		Expect(outcomes[0].Outcomes[0].Verdict).To(Equal(directive.Failed{Message: "permission denied"}))
		Expect(outcomes[0].Outcomes[1].Verdict).To(Equal(drift("missing")))
		Expect(outcomes[1].Outcomes[0].Verdict).To(Equal(directive.Conforms{}))
	})
})

var _ = Describe("Printing post-apply verdicts", func() {
	It("reports converged groups and hides untouched ones", func() {
		drifted := &scriptedKind{
			label:    "/home/.x",
			verdicts: []directive.Verdict{drift("missing"), directive.Conforms{}},
		}
		conforming := &scriptedKind{
			label:    "/home/.ok",
			verdicts: []directive.Verdict{directive.Conforms{}},
		}
		groups := []*config.Group{
			scriptedGroup("touched", drifted),
			scriptedGroup("untouched", conforming),
		}

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes)

		Expect(report.String()).To(Equal("touched: converged\n"))
	})

	It("reports blocked groups with their error and remaining drift", func() {
		failed := &scriptedKind{
			label:    "/home/.x",
			verdicts: []directive.Verdict{directive.Failed{Message: "boom"}},
		}
		drifted := &scriptedKind{
			label:    "/home/.y",
			verdicts: []directive.Verdict{drift("missing")},
		}
		groups := []*config.Group{scriptedGroup("g", failed, drifted)}

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes)

		Expect(report.String()).To(Equal(
			"g: blocked: boom\n" +
				"  /home/.x: error: boom\n" +
				"  /home/.y: missing\n",
		))
	})

	It("reports aborted groups with the apply error and untouched drift", func() {
		failing := &scriptedKind{
			label:    "/home/.x",
			verdicts: []directive.Verdict{drift("missing")},
			applyErr: os.ErrPermission,
		}
		untouched := &scriptedKind{
			label:    "/home/.y",
			verdicts: []directive.Verdict{drift("missing")},
		}
		groups := []*config.Group{scriptedGroup("g", failing, untouched)}

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes)

		Expect(report.String()).To(Equal(
			"g: aborted: permission denied\n" +
				"  /home/.x: error: permission denied\n" +
				"  /home/.y: missing\n",
		))
	})

	It("lists remaining drift when a re-check still doesn't conform", func() {
		still := &scriptedKind{
			label:    "/home/.x",
			verdicts: []directive.Verdict{drift("missing"), drift("still missing")},
		}
		groups := []*config.Group{scriptedGroup("g", still)}

		outcomes := engine.Check(groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes)

		Expect(report.String()).To(Equal("g:\n  /home/.x: still missing\n"))
	})
})
