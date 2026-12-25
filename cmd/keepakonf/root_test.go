package main

import (
	"bytes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/pflag"
)

// execute runs a fresh command tree — cobra accumulates flag state, so
// every spec gets its own.
func execute(args ...string) (string, error) {
	root := newRootCommand()
	out, errBuf := &bytes.Buffer{}, &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(errBuf)
	root.SetArgs(args)

	err := root.Execute()

	return out.String(), err
}

var _ = Describe("In the command tree", func() {
	Context("when invoked with --version", func() {
		It("prints `keepakonf <version>`", func() {
			Expect(execute("--version")).To(MatchRegexp(`^keepakonf \S+\n$`))
		})
	})

	Context("when invoked with --help", func() {
		It("lists all commands and run flags", func() {
			Expect(
				execute("--help"),
			).To(And(
				ContainSubstring("init"),
				ContainSubstring("sync"),
				ContainSubstring("context"),
				ContainSubstring("--apply"),
				ContainSubstring("--no-apply"),
				ContainSubstring("--group"),
				Not(ContainSubstring("--system-helper")), // helper arg stays hidden
			))
		})

		It("hides the completion subcommand", func() {
			Expect(execute("--help")).NotTo(ContainSubstring("completion"))
		})
	})

	Context("when invoked with `context`", func() {
		It("prints the determined vars", func() {
			Expect(
				execute("context"),
			).To(And(
				ContainSubstring("hostname:"),
				ContainSubstring("os:"),
				ContainSubstring("arch:"),
				ContainSubstring("confdir:"),
				Not(MatchRegexp(`(?m)^\w+:\s*$`)), // undetermined vars are hidden, not printed empty
			))
		})
	})

	DescribeTable("when conflicting flags are passed",
		func(group string, args ...string) {
			// cobra builds flag-group errors with fmt.Errorf — no typed
			// error to match, so assert the flag group it names.
			Expect(execute(args...)).Error().To(MatchError(And(
				ContainSubstring("flags in the group ["+group+"]"),
				ContainSubstring("none of the others can be"),
			)))
		},
		Entry("rejects apply with no-apply", "apply no-apply", "-a", "-n"),
		Entry("rejects verbose with quiet", "verbose quiet", "-v", "-q"),
		Entry("rejects verbose with quiet on a subcommand", "verbose quiet", "init", "-v", "-q"),
	)

	DescribeTable("when a run flag is combined with a subcommand",
		func(name string, args ...string) {
			Expect(execute(args...)).Error().To(And(
				BeAssignableToTypeOf(&pflag.NotExistError{}),
				HaveField("GetSpecifiedName()", Equal(name)),
			))
		},
		Entry("reports 'a' as an unknown flag", "a", "-a", "init"),
		Entry("reports 'n' as an unknown flag", "n", "-n", "context"),
		Entry("reports 'g' as an unknown flag", "g", "-g", "desktop", "sync"),
		Entry("reports 'a' as an unknown flag after the subcommand", "a", "init", "-a"),
	)

	Context("when given a positional arg", func() {
		It("rejects the arg as an unknown command", func() {
			// Untyped cobra error — assert the offending arg it reports.
			Expect(execute("desktop")).Error().To(MatchError(ContainSubstring(
				`unknown command "desktop"`,
			)))
		})
	})
})
