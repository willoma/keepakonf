package engine_test

import (
	"bytes"
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/engine"
)

// verboseReport renders one drifted directive's report at verbose
// verbosity — live is nil for a missing file.
func verboseReport(live *string, expected string) string {
	GinkgoHelper()

	run := &engine.Run{Verbosity: engine.Verbose, Groups: []engine.GroupState{{
		Name: "g",
		Directives: []engine.DirectiveState{{
			Label: "/home/.x",
			Verdict: directive.Drifted{
				Summary:  "content differs",
				Live:     live,
				Expected: &expected,
			},
		}},
	}}}

	var report bytes.Buffer

	engine.PrintReport(&report, run)

	return report.String()
}

var _ = Describe("Diffing drifted content in verbose reports", func() {
	It("shows a changed line with its surrounding context", func() {
		report := verboseReport(new("alpha\nbeta\ngamma\n"), "alpha\ndelta\ngamma\n")

		Expect(report).To(And(
			ContainSubstring("    --- live\n"),
			ContainSubstring("    +++ expected\n"),
			ContainSubstring("    @@ -1,3 +1,3 @@\n"),
			ContainSubstring("    -beta\n"),
			ContainSubstring("    +delta\n"),
			ContainSubstring("     alpha\n"),
			ContainSubstring("     gamma\n"),
		))
	})

	It("omits the line count in a single-line hunk header", func() {
		report := verboseReport(new("theme=light\n"), "theme=dark\n")

		Expect(report).To(And(
			ContainSubstring("    @@ -1 +1 @@\n"),
			ContainSubstring("    -theme=light\n"),
			ContainSubstring("    +theme=dark\n"),
		))
	})

	It("shows an inserted and a deleted line in one hunk", func() {
		report := verboseReport(new("a\nb\nc\n"), "a\nx\ny\nc\n")

		Expect(report).To(And(
			ContainSubstring("    @@ -1,3 +1,4 @@\n"),
			ContainSubstring("    -b\n"),
			ContainSubstring("    +x\n"),
			ContainSubstring("    +y\n"),
		))
	})

	It("diffs a missing file as all additions", func() {
		report := verboseReport(nil, "a\nb\n")

		Expect(report).To(And(
			ContainSubstring("    @@ -0,0 +1,2 @@\n"),
			ContainSubstring("    +a\n    +b\n"),
		))
	})

	It("marks a line whose trailing newline changed", func() {
		report := verboseReport(new("a\nb"), "a\nb\n")

		Expect(report).To(And(
			ContainSubstring("    -b\n    \\ No newline at end of file\n"),
			ContainSubstring("    +b\n"),
		))
	})

	It("splits distant changes into separate hunks", func() {
		var live strings.Builder

		for i := range 20 {
			fmt.Fprintf(&live, "l%d\n", i)
		}

		expected := strings.Replace(live.String(), "l0", "E0", 1)
		expected = strings.Replace(expected, "l19", "E19", 1)

		report := verboseReport(new(live.String()), expected)

		Expect(strings.Count(report, "    @@ ")).To(Equal(2))
	})
})
