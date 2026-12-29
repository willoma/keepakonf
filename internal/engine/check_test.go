package engine_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/runctx"
	"github.com/willoma/keepakonf/internal/when"
)

// probeKind records checks and applies, always conforming.
type probeKind struct {
	label   string
	checks  int
	applies int
}

func (kind *probeKind) Check(directive.Env) directive.Verdict {
	kind.checks++

	return directive.Conforms{}
}

func (kind *probeKind) Apply(directive.Env) error {
	kind.applies++

	return nil
}

func (kind *probeKind) Describe(directive.Env) string { return kind.label }

func (kind *probeKind) SystemOps(directive.Env) []elevate.SysOp { return nil }

// cond parses a `when` condition from its YAML text.
func cond(text string) *when.Cond {
	GinkgoHelper()

	var node yaml.Node

	Expect(yaml.Unmarshal([]byte(text), &node)).To(Succeed())

	value := &node
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		value = node.Content[0]
	}

	parsed, _, err := when.Parse(testRunCtx(), value)
	Expect(err).NotTo(HaveOccurred())

	return parsed
}

var _ = Describe("Checking conditional directives", func() {
	ctx := runctx.WithVars(context.Background(), "", map[string]string{"hostname": "desk"})

	It("skips every directive of a non-matching group", func() {
		probe := &probeKind{label: "a"}
		groups := []*config.Group{{
			Name:       "g",
			When:       cond("{hostname: other}"),
			Directives: []*directive.Directive{{Kind: probe}},
		}}

		outcomes := engine.Check(ctx, groups, directive.Env{})

		Expect(outcomes[0].Outcomes).To(ConsistOf(And(
			HaveField("Label", Equal("a")),
			HaveField("Verdict", Equal(directive.Skipped{})),
		)))
		Expect(probe.checks).To(BeZero())
		Expect(engine.AllConform(outcomes)).To(BeTrue())
	})

	It("skips only the non-matching directives", func() {
		skipped := &probeKind{label: "s"}
		checked := &probeKind{label: "c"}
		groups := []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				{Type: "stub", Kind: skipped, When: cond("{hostname: other}")},
				{Type: "stub", Kind: checked, When: cond("{hostname: desk}")},
			},
		}}

		outcomes := engine.Check(ctx, groups, directive.Env{})

		Expect(outcomes[0].Outcomes[0]).To(And(
			HaveField("Label", Equal("s")),
			HaveField("Verdict", Equal(directive.Skipped{})),
		))
		Expect(outcomes[0].Outcomes[1]).To(HaveField("Verdict", Equal(directive.Conforms{})))
		Expect(skipped.checks).To(BeZero())
		Expect(checked.checks).To(Equal(1))
	})

	It("conjoins the group condition with the directive condition", func() {
		probe := &probeKind{label: "a"}
		groups := []*config.Group{{
			Name: "g",
			When: cond("{hostname: other}"),
			Directives: []*directive.Directive{
				{Type: "stub", Kind: probe, When: cond("{hostname: desk}")},
			},
		}}

		outcomes := engine.Check(ctx, groups, directive.Env{})

		Expect(outcomes[0].Outcomes[0].Verdict).To(Equal(directive.Skipped{}))
		Expect(probe.checks).To(BeZero())
	})

	It("never applies skipped directives", func() {
		probe := &probeKind{label: "a"}
		groups := []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				{Type: "stub", Kind: probe, When: cond("{hostname: other}")},
			},
		}}

		outcomes := engine.Check(ctx, groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		Expect(probe.applies).To(BeZero())
	})
})
