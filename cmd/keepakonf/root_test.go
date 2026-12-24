package main

import (
	"bytes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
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
		stdout, err := execute("--version")
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).To(MatchRegexp(`^keepakonf \S+\n$`))
	})

	It("lists the full surface in --help", func() {
		stdout, err := execute("--help")
		Expect(err).NotTo(HaveOccurred())

		for _, expected := range []string{"init", "sync", "context", "--apply", "--no-apply", "--group"} {
			Expect(stdout).To(ContainSubstring(expected), "missing "+expected)
		}

		Expect(stdout).NotTo(ContainSubstring("--system-helper"), "helper arg must stay hidden")
	})

	It("prints the determined context vars on `context`", func() {
		stdout, err := execute("context")
		Expect(err).NotTo(HaveOccurred())

		for _, field := range []string{"hostname:", "os:", "arch:", "confdir:"} {
			Expect(stdout).To(ContainSubstring(field), "missing "+field)
		}

		Expect(stdout).NotTo(MatchRegexp(`(?m)^\w+:\s*$`), "no var should print empty")
	})

	It("hides the default completion subcommand", func() {
		stdout, err := execute("--help")
		Expect(err).NotTo(HaveOccurred())
		Expect(stdout).NotTo(ContainSubstring("completion"))
	})

	DescribeTable("rejects conflicting flags",
		func(args ...string) {
			_, err := execute(args...)
			Expect(err).To(HaveOccurred())
		},
		Entry("apply vs no-apply", "-a", "-n"),
		Entry("verbose vs quiet", "-v", "-q"),
		Entry("verbose vs quiet on a subcommand", "init", "-v", "-q"),
	)

	DescribeTable("rejects run flags combined with a subcommand",
		func(args ...string) {
			_, err := execute(args...)
			Expect(err).To(HaveOccurred())
		},
		Entry("-a init", "-a", "init"),
		Entry("-n context", "-n", "context"),
		Entry("-g desktop sync", "-g", "desktop", "sync"),
		Entry("init -a", "init", "-a"),
	)

	It("rejects positional args on the bare run", func() {
		_, err := execute("desktop")
		Expect(err).To(HaveOccurred())
	})
})
