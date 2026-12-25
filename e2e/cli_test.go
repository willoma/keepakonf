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
		func(expected string, args ...string) {
			Expect(
				keepakonf(args...),
			).To(And(
				gexec.Exit(2),
				HaveField("Err.Contents()", ContainSubstring(expected)),
			))
		},
		Entry("-a -n", "flags in the group [apply no-apply]", "-a", "-n"),
		Entry("-v -q", "flags in the group [verbose quiet]", "-v", "-q"),
		Entry("-a init", "unknown shorthand flag: 'a'", "-a", "init"),
		Entry("-n context", "unknown shorthand flag: 'n'", "-n", "context"),
		Entry("-g desktop sync", "unknown shorthand flag: 'g'", "-g", "desktop", "sync"),
		Entry("init -a", "unknown shorthand flag: 'a'", "init", "-a"),
		Entry("a positional group name", `unknown command "desktop"`, "desktop"),
		Entry("passwordless with a bogus action", `invalid argument "bogus"`, "passwordless", "bogus"),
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
		// Local run flags are scoped to the bare run — the subcommand
		// reports them as unknown.
		Expect(
			keepakonf("-a", "context"),
		).To(And(
			gexec.Exit(2),
			HaveField("Err.Contents()", ContainSubstring("unknown shorthand flag: 'a'")),
		))
	})

	It("reports errors as `keepakonf: <err>`", func() {
		Expect(
			keepakonf("init"),
		).To(HaveField("Err.Contents()", HavePrefix("keepakonf: ")))
	})
})
