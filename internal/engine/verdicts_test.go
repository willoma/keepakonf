package engine_test

import (
	"bytes"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/contextvars"
	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/engine"
)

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

		outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes, engine.Normal)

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

		outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes, engine.Normal)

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

		outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes, engine.Normal)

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

		outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
		engine.Apply(groups, directive.Env{}, outcomes)

		var report bytes.Buffer

		engine.PrintVerdicts(&report, outcomes, engine.Normal)

		Expect(report.String()).To(Equal("g:\n  /home/.x: still missing\n"))
	})

	Context("at quiet verbosity", func() {
		It("prints nothing when everything converged", func() {
			drifted := &scriptedKind{
				label:    "/home/.x",
				verdicts: []directive.Verdict{drift("missing"), directive.Conforms{}},
			}
			groups := []*config.Group{scriptedGroup("g", drifted)}

			outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
			engine.Apply(groups, directive.Env{}, outcomes)

			var report bytes.Buffer

			engine.PrintVerdicts(&report, outcomes, engine.Quiet)

			Expect(report.String()).To(BeEmpty())
		})

		It("prints only halted groups and failed directives", func() {
			failed := &scriptedKind{
				label:    "/home/.x",
				verdicts: []directive.Verdict{directive.Failed{Message: "boom"}},
			}
			drifted := &scriptedKind{
				label:    "/home/.y",
				verdicts: []directive.Verdict{drift("missing")},
			}
			converging := &scriptedKind{
				label:    "/home/.z",
				verdicts: []directive.Verdict{drift("missing"), directive.Conforms{}},
			}
			groups := []*config.Group{
				scriptedGroup("halted", failed, drifted),
				scriptedGroup("converged", converging),
			}

			outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
			engine.Apply(groups, directive.Env{}, outcomes)

			var report bytes.Buffer

			engine.PrintVerdicts(&report, outcomes, engine.Quiet)

			Expect(report.String()).To(Equal(
				"halted: blocked: boom\n" +
					"  /home/.x: error: boom\n",
			))
		})
	})

	Context("at verbose verbosity", func() {
		It("lists conforming directives after apply", func() {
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

			outcomes := engine.Check(&contextvars.Context{}, groups, directive.Env{})
			engine.Apply(groups, directive.Env{}, outcomes)

			var report bytes.Buffer

			engine.PrintVerdicts(&report, outcomes, engine.Verbose)

			Expect(report.String()).To(Equal(
				"touched: converged\n" +
					"  /home/.x: conforms\n" +
					"untouched: converged\n" +
					"  /home/.ok: conforms\n",
			))
		})
	})
})
