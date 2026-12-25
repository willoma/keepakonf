package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("the CLI surface", func() {
	It("prints `keepakonf <version>`", func() {
		Expect(
			runKeepakonfWithExitCode(0, nil, "--version"),
		).To(HaveField("Out.Contents()", MatchRegexp(`^keepakonf \S+\n$`)))
	})

	It("lists the surface in --help", func() {
		Expect(
			runKeepakonfWithExitCode(0, nil, "--help"),
		).To(HaveField("Out.Contents()", And(
			ContainSubstring("init"),
			ContainSubstring("sync"),
			ContainSubstring("context"),
			ContainSubstring("--apply"),
			ContainSubstring("--no-apply"),
			ContainSubstring("--group"),
		)))
	})

	DescribeTable("stubs unported slices with an operational error",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring("not implemented")))
		},
		Entry("for init", "init"),
		Entry("for init with a URL", "init", "https://example.com/cfg.git"),
		Entry("for sync", "sync"),
		Entry("for sync with a URL", "sync", "https://example.com/cfg.git"),
		Entry("for passwordless", "passwordless"),
		Entry("for passwordless enable", "passwordless", "enable"),
		Entry("for the hidden helper flag", "--system-helper"),
	)

	It("reaches the check/apply stub past a valid config", func() {
		// The bare run loads the config directory first, then falls
		// through to the engine stub.
		Expect(
			runKeepakonfWithExitCode(2, map[string]string{"keepakonf.yaml": ""}),
		).To(HaveField("Err.Contents()", ContainSubstring("not implemented")))
	})

	DescribeTable("rejects conflicting or misplaced flags with exit 2",
		func(expected string, args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("when apply and no-apply are both passed", "flags in the group [apply no-apply]", "-a", "-n"),
		Entry("when verbose and quiet are both passed", "flags in the group [verbose quiet]", "-v", "-q"),
		Entry("when -a precedes a subcommand", "unknown shorthand flag: 'a'", "-a", "init"),
		Entry("when -n precedes a subcommand", "unknown shorthand flag: 'n'", "-n", "context"),
		Entry("when -g precedes a subcommand", "unknown shorthand flag: 'g'", "-g", "desktop", "sync"),
		Entry("when -a trails a subcommand", "unknown shorthand flag: 'a'", "init", "-a"),
		Entry("when a positional group name is passed", `unknown command "desktop"`, "desktop"),
		Entry("when passwordless gets a bogus action", `invalid argument "bogus"`, "passwordless", "bogus"),
	)

	DescribeTable("keeps verbosity global",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring("not implemented")))
		},
		Entry("when -v precedes the subcommand", "-v", "init"),
		Entry("when -v trails the subcommand", "init", "-v"),
	)

	It("rejects -a/-n/-g combined with a subcommand", func() {
		// Local run flags are scoped to the bare run — the subcommand
		// reports them as unknown.
		Expect(
			runKeepakonfWithExitCode(2, nil, "-a", "context"),
		).To(HaveField("Err.Contents()", ContainSubstring("unknown shorthand flag: 'a'")))
	})

	It("reports errors as `keepakonf: <err>`", func() {
		Expect(
			runKeepakonfWithExitCode(2, nil, "init"),
		).To(HaveField("Err.Contents()", HavePrefix("keepakonf: ")))
	})
})
