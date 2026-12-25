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
		Entry("when a group file uses .yml", "base.yml", "[]\n", "rename"),
		Entry("when a top-level file is not YAML", "notes.txt", "hi\n", "top level"),
		Entry("when a group file holds invalid YAML", "a.yaml", "- [unclosed\n", "invalid YAML"),
		Entry("when directives is not a list", "a.yaml", "directives: nope\n", "'directives' must be a list"),
		Entry("when a directive is not a map", "a.yaml", "- just a string\n", "expected a map"),
		Entry("when a directive lacks type", "a.yaml", "- path: .x\n  content: hi\n", "missing required 'type'"),
		Entry("when a directive uses reserved type 'package'", "a.yaml", "- type: package\n", "not implemented"),
		Entry("when a directive uses reserved type 'dconf'", "a.yaml", "- type: dconf\n", "not implemented"),
		Entry("when a directive type is unknown", "a.yaml", "- type: bogus\n", "unknown directive type 'bogus'"),
		Entry("when a group file is a scalar", "a.yaml", "nope\n", "expected a list of directives or a map"),
		Entry("when a group file has a non-string key", "a.yaml", "1: x\n", "non-string key"),
		Entry("when a group file sets a reserved default", "a.yaml", "type: file\n", "reserved"),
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
		Entry("when keepakonf.yaml is not a map", "- x\n", "expected a YAML map"),
		Entry("when defaults is not a map", "defaults: nope\n", "'defaults:' must be a map"),
		Entry("when a default uses a reserved name", "defaults: {type: file}\n", "reserved"),
		Entry("when keepakonf.yaml holds invalid YAML", "a: [unclosed\n", "invalid YAML"),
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
		Entry("when keepakonf.yaml has an unknown key", "future_key: 1\n", "unknown key 'future_key'"),
		Entry("when remote is not a string", "remote: 5\n", "'remote' should be a string"),
		Entry("when the version stamp is newer", "version: '99.0.0'\n", "99.0.0"),
	)
})
