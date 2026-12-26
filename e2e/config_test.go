package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Driven through the bare run — loading errors exit 2; a clean load
// proceeds to the check engine, which reports conformance on the empty
// configs these specs use. Group *ordering* is covered by unit specs —
// check specs live in run_test.go.
var _ = Describe("Loading the configuration", func() {
	Context("when the config directory is missing", func() {
		It("fails, naming the missing directory", func() {
			// nil setup — no config dir is created.
			Expect(
				runKeepakonfWithExitCode(2, nil),
			).To(HaveField("Err.Contents()", ContainSubstring("config directory not found")))
		})
	})

	Context("when keepakonf.yaml is missing", func() {
		It("fails, naming the missing file", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig("a.yaml", "[]")),
			).To(HaveField("Err.Contents()", ContainSubstring("keepakonf.yaml")))
		})
	})

	DescribeTable("when a config file is malformed",
		func(name, content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig("keepakonf.yaml", "", name, content)),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("rejects a group file using .yml", "base.yml", "[]", "rename"),
		Entry("rejects a non-YAML top-level file", "notes.txt", "hi", "top level"),
		Entry("rejects a group file holding invalid YAML", "a.yaml", "- [unclosed", "invalid YAML"),
		Entry("rejects non-list directives", "a.yaml", "directives: nope", "'directives' must be a list"),
		Entry("rejects a non-map directive", "a.yaml", "- just a string", "expected a map"),
		Entry("rejects a directive lacking type", "a.yaml", "- path: .x\n  content: hi", "missing required 'type'"),
		Entry("rejects 'package' as an unknown type", "a.yaml", "- type: package", "unknown directive type 'package'"),
		Entry("rejects 'dconf' as an unknown type", "a.yaml", "- type: dconf", "unknown directive type 'dconf'"),
		Entry("rejects an unknown directive type", "a.yaml", "- type: bogus", "unknown directive type 'bogus'"),
		Entry("rejects a scalar group file", "a.yaml", "nope", "expected a list of directives or a map"),
		Entry("rejects a reserved group default", "a.yaml", "type: file", "reserved"),
	)

	Context("when a subdirectory holds payload files", func() {
		It("ignores the payload", func() {
			Expect(
				runKeepakonfWithExitCode(0, withConfig(
					"keepakonf.yaml", "",
					"base.yaml", "[]",
					"files/payload.txt", "x",
				)),
			).To(HaveField("Out.Contents()", ContainSubstring("everything conforms")))
		})
	})

	Context("when a group depends on an unknown group", func() {
		It("fails, naming the dependency", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"a.yaml", "depends: nope\ndirectives: []",
				)),
			).To(HaveField("Err.Contents()", ContainSubstring("unknown dependency 'nope'")))
		})
	})

	Context("when groups depend cyclically", func() {
		It("fails, naming the cycle", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"a.yaml", "depends: b",
					"b.yaml", "depends: a",
				)),
			).To(HaveField("Err.Contents()", ContainSubstring("cycle")))
		})
	})

	Context("when a directive is malformed", func() {
		It("names the path, group and index", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"base.yaml", "- type: file\n  path: .x\n  content: hi\n- type: bogus",
				)),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("base.yaml"),
				ContainSubstring("group 'base'"),
				ContainSubstring("directive #1"),
			)))
		})
	})

	Context("when a file directive is malformed", func() {
		It("names the path, group, index and offending argument", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"base.yaml", fileGroup(".x", "hi")+
						"\n- type: file\n  path: .y\n  content: yo\n  format: 'ini'",
				)),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("base.yaml"),
				ContainSubstring("group 'base'"),
				ContainSubstring("directive #1"),
				ContainSubstring("unrecognized argument 'format'"),
			)))
		})

		DescribeTable("when a file path is invalid",
			func(path, expected string) {
				Expect(
					runKeepakonfWithExitCode(2, withConfig(
						"keepakonf.yaml", "",
						"a.yaml", fileGroup(path, "x"),
					)),
				).To(HaveField("Err.Contents()", ContainSubstring(expected)))
			},
			Entry("rejects a path escaping home", "../elsewhere", "escapes"),
			Entry("rejects an empty path", "'.'", "empty"),
		)

		DescribeTable("when a required file argument is missing",
			func(directives string) {
				Expect(
					runKeepakonfWithExitCode(2, withConfig(
						"keepakonf.yaml", "",
						"a.yaml", directives,
					)),
				).To(HaveField("Err.Contents()", ContainSubstring("requires")))
			},
			Entry("requires 'content'", "- type: file\n  path: .x"),
			Entry("requires 'path'", "- type: file\n  content: x"),
		)
	})

	DescribeTable("when keepakonf.yaml is malformed",
		func(content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig("keepakonf.yaml", content)),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("rejects a non-map document", "- x", "expected a YAML map"),
		Entry("rejects non-map defaults", "defaults: nope", "'defaults:' must be a map"),
		Entry("rejects a reserved default name", "defaults: {type: file}", "reserved"),
		Entry("rejects invalid YAML", "a: [unclosed", "invalid YAML"),
	)

	DescribeTable("when keepakonf.yaml has a tolerated quirk",
		func(content, expected string) {
			// The exit-0 assertion doubles as the "load succeeded" marker.
			Expect(
				runKeepakonfWithExitCode(0, withConfig("keepakonf.yaml", content)),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("keepakonf: warning:"),
				ContainSubstring(expected),
			)))
		},
		Entry("warns about an unknown key but loads", "future_key: 1", "unknown key 'future_key'"),
		Entry("warns about a non-string remote but loads", "remote: 5", "'remote' should be a string"),
		Entry("warns about a newer version stamp but loads", "version: '99.0.0'", "99.0.0"),
	)
})
