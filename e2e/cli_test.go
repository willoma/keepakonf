package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("the CLI surface", func() {
	It("prints `keepakonf <version>`", func() {
		session := keepakonf("--version")
		Expect(session.ExitCode()).To(Equal(0))

		Expect(session.Out.Contents()).To(MatchRegexp(`^keepakonf \S+\n$`))
	})

	It("lists the surface in --help", func() {
		session := keepakonf("--help")
		Expect(session.ExitCode()).To(Equal(0))

		Expect(session.Out.Contents()).To(And(
			ContainSubstring("init"),
			ContainSubstring("sync"),
			ContainSubstring("context"),
			ContainSubstring("--apply"),
			ContainSubstring("--no-apply"),
			ContainSubstring("--group"),
		))
	})

	DescribeTable("stubs unported slices with an operational error",
		func(args ...string) {
			session := keepakonf(args...)
			Expect(session.ExitCode()).To(Equal(2))
			Expect(session.Err.Contents()).To(ContainSubstring("not implemented"))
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

		session := keepakonfIn(xdg)
		Expect(session.ExitCode()).To(Equal(2))
		Expect(session.Err.Contents()).To(ContainSubstring("not implemented"))
	})

	DescribeTable("rejects conflicting or misplaced flags with exit 2",
		func(args ...string) {
			session := keepakonf(args...)
			Expect(session.ExitCode()).To(Equal(2))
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
			session := keepakonf(args...)
			Expect(session.ExitCode()).To(Equal(2))
			Expect(session.Err.Contents()).To(ContainSubstring("not implemented"))
		},
		Entry("before the subcommand", "-v", "init"),
		Entry("after the subcommand", "init", "-v"),
	)

	It("rejects -a/-n/-g combined with a subcommand", func() {
		// clap parses these then refuses the combination; cobra's flag
		// scoping rejects them at parse time — either way exit 2.
		session := keepakonf("-a", "context")
		Expect(session.ExitCode()).To(Equal(2))
	})

	It("reports errors as `keepakonf: <err>`", func() {
		session := keepakonf("init")
		Expect(session.Err.Contents()).To(HavePrefix("keepakonf: "))
	})
})
