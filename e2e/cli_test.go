package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("In the CLI surface", func() {
	Context("when the version is requested", func() {
		It("prints `keepakonf <version>`", func() {
			Expect(
				runKeepakonfWithExitCode(0, nil, "--version"),
			).To(HaveField("Out.Contents()", BeEquivalentTo("keepakonf "+e2eVersion+"\n")))
		})
	})

	Context("when help is requested", func() {
		It("lists all commands and run flags", func() {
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
	})

	DescribeTable("when an unimplemented command is invoked",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring("not implemented")))
		},
		Entry("reports 'not implemented' for init", "init"),
		Entry("reports 'not implemented' for init with a URL", "init", "https://example.com/cfg.git"),
		Entry("reports 'not implemented' for sync", "sync"),
		Entry("reports 'not implemented' for sync with a URL", "sync", "https://example.com/cfg.git"),
		Entry("reports 'not implemented' for passwordless", "passwordless"),
		Entry("reports 'not implemented' for passwordless enable", "passwordless", "enable"),
		Entry("reports 'not implemented' for the hidden helper flag", "--system-helper"),
	)

	Context("when the config is valid", func() {
		It("runs the check engine and reports conformance", func() {
			// The bare run loads the config directory first, then checks
			// every directive — an empty config conforms.
			Expect(
				runKeepakonfWithExitCode(0, withConfig(map[string]string{"keepakonf.yaml": ""})),
			).To(HaveField("Out.Contents()", ContainSubstring("everything conforms")))
		})
	})

	DescribeTable("when conflicting flags are passed",
		func(expected string, args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("rejects apply with no-apply", "flags in the group [apply no-apply]", "-a", "-n"),
		Entry("rejects verbose with quiet", "flags in the group [verbose quiet]", "-v", "-q"),
	)

	DescribeTable("when run flags or args are misplaced",
		func(expected string, args ...string) {
			// Local run flags are scoped to the bare run — a subcommand
			// reports them as unknown.
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("reports 'a' as unknown before a subcommand", "unknown shorthand flag: 'a'", "-a", "init"),
		Entry("reports 'n' as unknown before a subcommand", "unknown shorthand flag: 'n'", "-n", "context"),
		Entry("reports 'g' as unknown before a subcommand", "unknown shorthand flag: 'g'", "-g", "desktop", "sync"),
		Entry("reports 'a' as unknown after a subcommand", "unknown shorthand flag: 'a'", "init", "-a"),
		Entry("reports 'desktop' as an unknown command", `unknown command "desktop"`, "desktop"),
		Entry("reports 'bogus' as an invalid argument", `invalid argument "bogus"`, "passwordless", "bogus"),
	)

	DescribeTable("when -v is combined with a subcommand",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, nil, args...),
			).To(HaveField("Err.Contents()", ContainSubstring("not implemented")))
		},
		Entry("accepts the flag before the subcommand", "-v", "init"),
		Entry("accepts the flag after the subcommand", "init", "-v"),
	)

	Context("when a command fails", func() {
		It("reports the error as `keepakonf: <err>`", func() {
			Expect(
				runKeepakonfWithExitCode(2, nil, "init"),
			).To(HaveField("Err.Contents()", HavePrefix("keepakonf: ")))
		})
	})
})
