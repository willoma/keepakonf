package engine_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/engine"
	"github.com/willoma/keepakonf/internal/runctx"
)

// testRunCtx builds a run context with no gathered system data.
func testRunCtx() *runctx.Context {
	GinkgoHelper()

	return runctx.NewFrom(context.Background(), "", "", "missing", "also-missing")
}

// stubKind is a directive kind returning a fixed label and verdict.
type stubKind struct {
	label   string
	verdict directive.Verdict
	needs   elevate.Needs
}

func (kind stubKind) Check(*runctx.Context) directive.Verdict { return kind.verdict }
func (stubKind) Apply(*runctx.Context) error                  { return nil }
func (kind stubKind) Describe(*runctx.Context) string         { return kind.label }
func (kind stubKind) Needs(*runctx.Context) elevate.Needs     { return kind.needs }

// runFor builds the run and checks it.
func runFor(ctx *runctx.Context, groups []*config.Group) *engine.Run {
	GinkgoHelper()

	run := engine.BuildRun(ctx, groups, engine.Normal)
	engine.Check(ctx, run)

	return run
}

// stubDirective builds a directive whose kind returns verdict.
func stubDirective(label string, verdict directive.Verdict) *directive.Directive {
	return &directive.Directive{Type: "stub", Kind: stubKind{label: label, verdict: verdict}}
}

var _ = Describe("Checking groups", func() {
	It("checks every directive in every group, in run order", func() {
		groups := []*config.Group{
			{Name: "first", Directives: []*directive.Directive{
				stubDirective("a", directive.Conforms{}),
				stubDirective("b", directive.Drifted{Summary: "missing"}),
			}},
			{Name: "second", Directives: []*directive.Directive{
				stubDirective("c", directive.Failed{Message: "boom"}),
			}},
		}

		run := runFor(testRunCtx(), groups)

		Expect(run.Groups).To(HaveLen(2))
		Expect(run.Groups[0].Name).To(Equal("first"))
		Expect(run.Groups[0].Directives).To(HaveLen(2))
		Expect(run.Groups[0].Directives[0]).To(And(
			HaveField("Label", Equal("a")),
			HaveField("Verdict", Equal(directive.Conforms{})),
		))
		Expect(run.Groups[0].Directives[1]).To(And(
			HaveField("Label", Equal("b")),
			HaveField("Verdict", Equal(directive.Drifted{Summary: "missing"})),
		))
		Expect(run.Groups[1].Name).To(Equal("second"))
		Expect(run.Groups[1].Directives).To(ConsistOf(And(
			HaveField("Label", Equal("c")),
			HaveField("Verdict", Equal(directive.Failed{Message: "boom"})),
		)))
	})

	It("checks a real file directive against home", func() {
		home := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(home, ".ok"), []byte("hi"), 0o644)).To(Succeed())

		groups := []*config.Group{{
			Name: "g",
			Directives: []*directive.Directive{
				{Type: "file", Kind: &directive.File{
					Target:  directive.HomeTarget{Rel: ".ok"},
					Content: []byte("hi"),
				}},
				{Type: "file", Kind: &directive.File{
					Target:  directive.HomeTarget{Rel: ".missing"},
					Content: []byte("hi"),
				}},
			},
		}}

		ctx := runctx.NewFrom(context.Background(), home, "", "missing", "also-missing")
		run := runFor(ctx, groups)

		Expect(run.Groups).To(HaveLen(1))
		Expect(run.Groups[0].Directives).To(HaveLen(2))
		Expect(run.Groups[0].Directives[0]).To(And(
			HaveField("Label", Equal(filepath.Join(home, ".ok"))),
			HaveField("Verdict", Equal(directive.Conforms{})),
		))
		Expect(run.Groups[0].Directives[1]).To(And(
			HaveField("Label", Equal(filepath.Join(home, ".missing"))),
			HaveField("Verdict", BeAssignableToTypeOf(directive.Drifted{})),
		))
	})
})

var _ = Describe("Reporting conformance", func() {
	DescribeTable("when checking AllConform",
		func(verdict directive.Verdict, expected bool) {
			run := &engine.Run{Groups: []engine.GroupState{{
				Name:       "g",
				Directives: []engine.DirectiveState{{Label: "x", Verdict: verdict}},
			}}}
			Expect(engine.AllConform(run)).To(Equal(expected))
		},
		Entry("counts Conforms", directive.Conforms{}, true),
		Entry("counts Skipped", directive.Skipped{}, true),
		Entry("rejects Drifted", directive.Drifted{Summary: "missing"}, false),
		Entry("rejects Failed", directive.Failed{Message: "boom"}, false),
	)

	It("conforms when there are no groups", func() {
		Expect(engine.AllConform(&engine.Run{})).To(BeTrue())
	})
})

var _ = Describe("Printing the report", func() {
	It("groups non-conforming directives under their group name in run order", func() {
		run := &engine.Run{Verbosity: engine.Normal, Groups: []engine.GroupState{
			{Name: "a", Directives: []engine.DirectiveState{
				{Label: "/home/.x", Verdict: directive.Drifted{Summary: "missing"}},
				{Label: "/home/.y", Verdict: directive.Failed{Message: "/home/.y is a directory"}},
			}},
			{Name: "b", Directives: []engine.DirectiveState{
				{Label: "/home/.z", Verdict: directive.Drifted{Summary: "content differs"}},
			}},
		}}

		var report bytes.Buffer

		engine.PrintReport(&report, run)

		Expect(report.String()).To(Equal(
			"a:\n" +
				"  /home/.x: missing\n" +
				"  /home/.y: error: /home/.y is a directory\n" +
				"b:\n" +
				"  /home/.z: content differs\n",
		))
	})

	It("hides conforming directives and groups", func() {
		run := &engine.Run{Verbosity: engine.Normal, Groups: []engine.GroupState{
			{Name: "hidden", Directives: []engine.DirectiveState{
				{Label: "/home/.ok", Verdict: directive.Conforms{}},
				{Label: "/home/.skipped", Verdict: directive.Skipped{}},
			}},
			{Name: "shown", Directives: []engine.DirectiveState{
				{Label: "/home/.ok", Verdict: directive.Conforms{}},
				{Label: "/home/.x", Verdict: directive.Drifted{Summary: "missing"}},
			}},
		}}

		var report bytes.Buffer

		engine.PrintReport(&report, run)

		Expect(report.String()).To(Equal("shown:\n  /home/.x: missing\n"))
	})

	It("lists conforming and skipped directives at verbose verbosity", func() {
		run := &engine.Run{Verbosity: engine.Verbose, Groups: []engine.GroupState{
			{Name: "a", Directives: []engine.DirectiveState{
				{Label: "/home/.ok", Verdict: directive.Conforms{}},
				{Label: "/home/.s", Verdict: directive.Skipped{}},
				{Label: "/home/.x", Verdict: directive.Drifted{Summary: "missing"}},
			}},
		}}

		var report bytes.Buffer

		engine.PrintReport(&report, run)

		Expect(report.String()).To(Equal(
			"a:\n" +
				"  /home/.ok: conforms\n" +
				"  /home/.s: skipped\n" +
				"  /home/.x: missing\n",
		))
	})

	It("prints only failed directives at quiet verbosity", func() {
		run := &engine.Run{Verbosity: engine.Quiet, Groups: []engine.GroupState{
			{Name: "a", Directives: []engine.DirectiveState{
				{Label: "/home/.x", Verdict: directive.Drifted{Summary: "missing"}},
				{Label: "/home/.y", Verdict: directive.Failed{Message: "boom"}},
			}},
			{Name: "b", Directives: []engine.DirectiveState{
				{Label: "/home/.z", Verdict: directive.Drifted{Summary: "content differs"}},
			}},
		}}

		var report bytes.Buffer

		engine.PrintReport(&report, run)

		Expect(report.String()).To(Equal("a:\n  /home/.y: error: boom\n"))
	})
})
