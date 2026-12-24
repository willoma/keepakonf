package main

import (
	"bytes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/success"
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
		stdout := Successfully(execute("--help"))

		Expect(stdout).To(And(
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
		stdout := Successfully(execute("context"))

		Expect(stdout).To(And(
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
		func(args ...string) {
			Expect(execute(args...)).Error().To(HaveOccurred())
		},
		Entry("apply vs no-apply", "-a", "-n"),
		Entry("verbose vs quiet", "-v", "-q"),
		Entry("verbose vs quiet on a subcommand", "init", "-v", "-q"),
	)

	DescribeTable("rejects run flags combined with a subcommand",
		func(args ...string) {
			Expect(execute(args...)).Error().To(HaveOccurred())
		},
		Entry("-a init", "-a", "init"),
		Entry("-n context", "-n", "context"),
		Entry("-g desktop sync", "-g", "desktop", "sync"),
		Entry("init -a", "init", "-a"),
	)

	It("rejects positional args on the bare run", func() {
		Expect(execute("desktop")).Error().To(HaveOccurred())
	})
})
