package e2e_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Driven through the bare run — loading errors exit 2; a clean load
// then hits the engine stub ("not implemented"), which doubles as the
// "load succeeded" marker until the run ticket lands. Group *ordering*
// is covered by unit specs — nothing prints groups yet.
var _ = Describe("config loading", func() {
	It("errors when the config directory is missing", func() {
		// nil files — no config dir is created.
		Expect(
			runKeepakonfWithExitCode(2, nil),
		).To(HaveField("Err.Contents()", ContainSubstring("config directory not found")))
	})

	It("errors when keepakonf.yaml is missing", func() {
		Expect(
			runKeepakonfWithExitCode(2, map[string]string{"a.yaml": "[]\n"}),
		).To(HaveField("Err.Contents()", ContainSubstring("keepakonf.yaml")))
	})

	DescribeTable("errors on file-shape violations with exit 2",
		func(name, content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, map[string]string{
					"keepakonf.yaml": "",
					name:             content,
				}),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry(".yml extension", "base.yml", "[]\n", "rename"),
		Entry("non-YAML top-level file", "notes.txt", "hi\n", "top level"),
		Entry("invalid YAML in a group", "a.yaml", "- [unclosed\n", "invalid YAML"),
		Entry("directives must be a list", "a.yaml", "directives: nope\n", "'directives' must be a list"),
		Entry("non-map directive", "a.yaml", "- just a string\n", "expected a map"),
		Entry("directive without type", "a.yaml", "- path: .x\n  content: hi\n", "missing required 'type'"),
		Entry("reserved type package", "a.yaml", "- type: package\n", "not implemented"),
		Entry("reserved type dconf", "a.yaml", "- type: dconf\n", "not implemented"),
		Entry("unknown directive type", "a.yaml", "- type: bogus\n", "unknown directive type 'bogus'"),
		Entry("scalar group file", "a.yaml", "nope\n", "expected a list of directives or a map"),
		Entry("non-string group key", "a.yaml", "1: x\n", "non-string key"),
		Entry("reserved group default", "a.yaml", "type: file\n", "reserved"),
	)

	It("ignores subdirectory payloads", func() {
		Expect(
			runKeepakonfWithExitCode(2, map[string]string{
				"keepakonf.yaml":    "",
				"base.yaml":         "[]\n",
				"files/payload.txt": "x\n",
			}),
		).To(HaveField("Err.Contents()", ContainSubstring("not implemented")))
	})

	It("rejects an unknown dependency", func() {
		Expect(
			runKeepakonfWithExitCode(2, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         "depends: nope\ndirectives: []\n",
			}),
		).To(HaveField("Err.Contents()", ContainSubstring("unknown dependency 'nope'")))
	})

	It("rejects a dependency cycle", func() {
		Expect(
			runKeepakonfWithExitCode(2, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         "depends: b\n",
				"b.yaml":         "depends: a\n",
			}),
		).To(HaveField("Err.Contents()", ContainSubstring("cycle")))
	})

	It("names path, group and index in directive errors", func() {
		Expect(
			runKeepakonfWithExitCode(2, map[string]string{
				"keepakonf.yaml": "",
				"base.yaml":      "- type: file\n  path: .x\n  content: hi\n- type: bogus\n",
			}),
		).To(HaveField("Err.Contents()", And(
			ContainSubstring("base.yaml"),
			ContainSubstring("group 'base'"),
			ContainSubstring("directive #1"),
		)))
	})

	DescribeTable("tool-config violations exit 2",
		func(content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, map[string]string{"keepakonf.yaml": content}),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("non-map keepakonf.yaml", "- x\n", "expected a YAML map"),
		Entry("non-map defaults", "defaults: nope\n", "'defaults:' must be a map"),
		Entry("reserved default", "defaults: {type: file}\n", "reserved"),
		Entry("invalid YAML", "a: [unclosed\n", "invalid YAML"),
	)

	DescribeTable("warnings load anyway",
		func(content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, map[string]string{"keepakonf.yaml": content}),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("keepakonf: warning:"),
				ContainSubstring(expected),
				// Load succeeded — the run then hit the engine stub.
				ContainSubstring("not implemented"),
			)))
		},
		Entry("unknown key", "future_key: 1\n", "unknown key 'future_key'"),
		Entry("non-string remote", "remote: 5\n", "'remote' should be a string"),
		Entry("newer version stamp", "version: '99.0.0'\n", "99.0.0"),
	)
})
