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
				runKeepakonfWithExitCode(2, withConfig(map[string]string{"a.yaml": "[]\n"})),
			).To(HaveField("Err.Contents()", ContainSubstring("keepakonf.yaml")))
		})
	})

	DescribeTable("when a config file is malformed",
		func(name, content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(map[string]string{
					"keepakonf.yaml": "",
					name:             content,
				})),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("rejects a group file using .yml", "base.yml", "[]\n", "rename"),
		Entry("rejects a non-YAML top-level file", "notes.txt", "hi\n", "top level"),
		Entry("rejects a group file holding invalid YAML", "a.yaml", "- [unclosed\n", "invalid YAML"),
		Entry("rejects non-list directives", "a.yaml", "directives: nope\n", "'directives' must be a list"),
		Entry("rejects a non-map directive", "a.yaml", "- just a string\n", "expected a map"),
		Entry("rejects a directive lacking type", "a.yaml", "- path: .x\n  content: hi\n", "missing required 'type'"),
		Entry("rejects 'package' as an unknown type", "a.yaml", "- type: package\n", "unknown directive type 'package'"),
		Entry("rejects 'dconf' as an unknown type", "a.yaml", "- type: dconf\n", "unknown directive type 'dconf'"),
		Entry("rejects an unknown directive type", "a.yaml", "- type: bogus\n", "unknown directive type 'bogus'"),
		Entry("rejects a scalar group file", "a.yaml", "nope\n", "expected a list of directives or a map"),
		Entry("rejects a non-string group key", "a.yaml", "1: x\n", "non-string key"),
		Entry("rejects a reserved group default", "a.yaml", "type: file\n", "reserved"),
	)

	Context("when a subdirectory holds payload files", func() {
		It("ignores the payload", func() {
			Expect(
				runKeepakonfWithExitCode(0, withConfig(map[string]string{
					"keepakonf.yaml":    "",
					"base.yaml":         "[]\n",
					"files/payload.txt": "x\n",
				})),
			).To(HaveField("Out.Contents()", ContainSubstring("everything conforms")))
		})
	})

	Context("when a group depends on an unknown group", func() {
		It("fails, naming the dependency", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(map[string]string{
					"keepakonf.yaml": "",
					"a.yaml":         "depends: nope\ndirectives: []\n",
				})),
			).To(HaveField("Err.Contents()", ContainSubstring("unknown dependency 'nope'")))
		})
	})

	Context("when groups depend cyclically", func() {
		It("fails, naming the cycle", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(map[string]string{
					"keepakonf.yaml": "",
					"a.yaml":         "depends: b\n",
					"b.yaml":         "depends: a\n",
				})),
			).To(HaveField("Err.Contents()", ContainSubstring("cycle")))
		})
	})

	Context("when a directive is malformed", func() {
		It("names the path, group and index", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(map[string]string{
					"keepakonf.yaml": "",
					"base.yaml":      "- type: file\n  path: .x\n  content: hi\n- type: bogus\n",
				})),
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
				runKeepakonfWithExitCode(2, withConfig(map[string]string{
					"keepakonf.yaml": "",
					"base.yaml": fileGroup(".x", "hi") +
						"- type: file\n  path: .y\n  content: yo\n  format: 'ini'\n",
				})),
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
					runKeepakonfWithExitCode(2, withConfig(map[string]string{
						"keepakonf.yaml": "",
						"a.yaml":         fileGroup(path, "x"),
					})),
				).To(HaveField("Err.Contents()", ContainSubstring(expected)))
			},
			Entry("rejects a path escaping home", "../elsewhere", "escapes"),
			Entry("rejects an empty path", "'.'", "empty"),
		)

		DescribeTable("when a required file argument is missing",
			func(directives string) {
				Expect(
					runKeepakonfWithExitCode(2, withConfig(map[string]string{
						"keepakonf.yaml": "",
						"a.yaml":         directives,
					})),
				).To(HaveField("Err.Contents()", ContainSubstring("requires")))
			},
			Entry("requires 'content'", "- type: file\n  path: .x\n"),
			Entry("requires 'path'", "- type: file\n  content: x\n"),
		)
	})

	DescribeTable("when keepakonf.yaml is malformed",
		func(content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(map[string]string{"keepakonf.yaml": content})),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("rejects a non-map document", "- x\n", "expected a YAML map"),
		Entry("rejects non-map defaults", "defaults: nope\n", "'defaults:' must be a map"),
		Entry("rejects a reserved default name", "defaults: {type: file}\n", "reserved"),
		Entry("rejects invalid YAML", "a: [unclosed\n", "invalid YAML"),
	)

	DescribeTable("when keepakonf.yaml has a tolerated quirk",
		func(content, expected string) {
			// The exit-0 assertion doubles as the "load succeeded" marker.
			Expect(
				runKeepakonfWithExitCode(0, withConfig(map[string]string{"keepakonf.yaml": content})),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("keepakonf: warning:"),
				ContainSubstring(expected),
			)))
		},
		Entry("warns about an unknown key but loads", "future_key: 1\n", "unknown key 'future_key'"),
		Entry("warns about a non-string remote but loads", "remote: 5\n", "'remote' should be a string"),
		Entry("warns about a newer version stamp but loads", "version: '99.0.0'\n", "99.0.0"),
	)
})
