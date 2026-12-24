package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

var _ = Describe("the CLI surface", func() {
	It("prints `keepakonf <version>`", func() {
		Expect(
			keepakonf("--version"),
		).To(And(
			gexec.Exit(0),
			HaveField("Out.Contents()", MatchRegexp(`^keepakonf \S+\n$`)),
		))
	})

	It("lists the surface in --help", func() {
		Expect(
			keepakonf("--help"),
		).To(And(
			gexec.Exit(0),
			HaveField("Out.Contents()", And(
				ContainSubstring("init"),
				ContainSubstring("sync"),
				ContainSubstring("context"),
				ContainSubstring("--apply"),
				ContainSubstring("--no-apply"),
				ContainSubstring("--group"),
			)),
		))
	})

	DescribeTable("stubs unported slices with an operational error",
		func(args ...string) {
			Expect(
				keepakonf(args...),
			).To(And(
				gexec.Exit(2),
				HaveField("Err.Contents()", ContainSubstring("not implemented")),
			))
		},
		Entry("init", "init"),
		Entry("init with a URL", "init", "https://example.com/cfg.git"),
		Entry("sync", "sync"),
		Entry("sync with a URL", "sync", "https://example.com/cfg.git"),
		Entry("passwordless", "passwordless"),
		Entry("passwordless enable", "passwordless", "enable"),
		Entry("the hidden helper flag", "--system-helper"),
	)

	It("reaches the check/apply stub past a valid config", func() {
		// The bare run loads the config directory first — it needs the
		// isolated environment, then falls through to the engine stub.
		xdg := GinkgoT().TempDir()
		confdir(xdg)

		Expect(

			keepakonfIn(xdg),
		).To(And(
			gexec.Exit(2),
			HaveField("Err.Contents()", ContainSubstring("not implemented")),
		))
	})

	DescribeTable("rejects conflicting or misplaced flags with exit 2",
		func(args ...string) {
			Expect(
				keepakonf(args...),
			).To(gexec.Exit(2))
		},
		Entry("-a -n", "-a", "-n"),
		Entry("-v -q", "-v", "-q"),
		Entry("-a init", "-a", "init"),
		Entry("-n context", "-n", "context"),
		Entry("-g desktop sync", "-g", "desktop", "sync"),
		Entry("init -a", "init", "-a"),
		Entry("a positional group name", "desktop"),
		Entry("passwordless with a bogus action", "passwordless", "bogus"),
	)

	DescribeTable("keeps verbosity global",
		func(args ...string) {
			Expect(
				keepakonf(args...),
			).To(And(
				gexec.Exit(2),
				HaveField("Err.Contents()", ContainSubstring("not implemented")),
			))
		},
		Entry("before the subcommand", "-v", "init"),
		Entry("after the subcommand", "init", "-v"),
	)

	It("rejects -a/-n/-g combined with a subcommand", func() {
		// clap parses these then refuses the combination; cobra's flag
		// scoping rejects them at parse time — either way exit 2.
		Expect(
			keepakonf("-a", "context"),
		).To(gexec.Exit(2))
	})

	It("reports errors as `keepakonf: <err>`", func() {
		Expect(
			keepakonf("init"),
		).To(HaveField("Err.Contents()", HavePrefix("keepakonf: ")))
	})
})
