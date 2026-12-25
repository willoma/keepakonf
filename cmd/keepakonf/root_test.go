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

var _ = Describe("the command tree", func() {
	It("prints the version as `keepakonf <version>`", func() {
		Expect(execute("--version")).To(MatchRegexp(`^keepakonf \S+\n$`))
	})

	It("lists the full surface in --help", func() {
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

	It("prints the determined context vars on `context`", func() {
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

	It("hides the default completion subcommand", func() {
		Expect(execute("--help")).NotTo(ContainSubstring("completion"))
	})

	DescribeTable("rejects conflicting flags",
		func(group string, args ...string) {
			// cobra builds flag-group errors with fmt.Errorf — no typed
			// error to match, so assert the flag group it names.
			Expect(execute(args...)).Error().To(MatchError(And(
				ContainSubstring("flags in the group ["+group+"]"),
				ContainSubstring("none of the others can be"),
			)))
		},
		Entry("when apply and no-apply are both passed", "apply no-apply", "-a", "-n"),
		Entry("when verbose and quiet are both passed", "verbose quiet", "-v", "-q"),
		Entry("when verbose and quiet are both passed to a subcommand", "verbose quiet", "init", "-v", "-q"),
	)

	DescribeTable("rejects run flags combined with a subcommand",
		func(name string, args ...string) {
			Expect(execute(args...)).Error().To(And(
				BeAssignableToTypeOf(&pflag.NotExistError{}),
				HaveField("GetSpecifiedName()", Equal(name)),
			))
		},
		Entry("when -a precedes the subcommand", "a", "-a", "init"),
		Entry("when -n precedes the subcommand", "n", "-n", "context"),
		Entry("when -g precedes the subcommand", "g", "-g", "desktop", "sync"),
		Entry("when -a trails the subcommand", "a", "init", "-a"),
	)

	It("rejects positional args on the bare run", func() {
		// Untyped cobra error — assert the offending arg it reports.
		Expect(execute("desktop")).Error().To(MatchError(ContainSubstring(
			`unknown command "desktop"`,
		)))
	})
})
