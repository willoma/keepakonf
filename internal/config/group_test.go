package config_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Parsing a group file", func() {
	DescribeTable("when a group file is malformed",
		func(content, expected string) {
			dir := confdir()
			write(dir, "a.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(filepath.Join(dir, "a.yaml"), expected))
		},
		Entry("rejects an empty file", "", "expected a list of directives or a map"),
		Entry("rejects a scalar", "nope\n", "expected a list of directives or a map"),
		Entry("rejects a non-string key", "1: x\n", "non-string key in group file"),
		Entry("rejects a non-string description", "description: 5\n", "'description' must be a string"),
		Entry("rejects non-list directives", "directives: nope\n", "'directives' must be a list"),
		Entry("rejects a non-string depends entry", "depends: [5]\n", "'depends' entries must be group names (strings)"),
		Entry("rejects invalid YAML", "- [unclosed\n", "invalid YAML"),
		Entry("rejects a reserved default name", "type: file\n", "cannot be set as a default"),
	)

	Context("when a group file is a bare directive list", func() {
		It("parses the group", func() {
			dir := confdir()
			write(dir, "a.yaml", "- type: file\n  path: .x\n  content: hi\n")

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", HaveExactElements(
				And(
					HaveField("Name", Equal("a")),
					HaveField("Directives", ContainElement(HaveField("Type", Equal("file")))),
				),
			)))
		})
	})

	Context("when a group file maps group settings", func() {
		It("collects description, depends, when and defaults", func() {
			dir := confdir()
			write(dir, "b.yaml", "depends: a\n")
			write(dir, "a.yaml",
				"description: Desktop\nwhen: {hostname: h}\nuser: willow\ndirectives: []\n")

			// a runs first — b depends on it
			Expect(
				loadOK(dir),
			).To(HaveField("Groups", HaveExactElements(
				And(
					HaveField("Name", Equal("a")),
					HaveField("Description", Equal("Desktop")),
					HaveField("When", Not(BeNil())),
					HaveField("Directives", BeEmpty()),
				),
				And(
					HaveField("Name", Equal("b")),
					HaveField("Depends", Equal([]string{"a"})),
				),
			)))
		})
	})

	DescribeTable("for the depends key",
		func(content string, expected []string) {
			dir := confdir()
			write(dir, "base.yaml", "[]\n")
			write(dir, "a.yaml", content)

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", And(
				HaveLen(2),
				ContainElement(And(
					HaveField("Name", Equal("a")),
					HaveField("Depends", Equal(expected)),
				)),
			)))
		},
		Entry("accepts a single string", "depends: base\n", []string{"base"}),
		Entry("accepts a list", "depends: [base]\n", []string{"base"}),
		Entry("accepts null", "depends:\n", nil),
		Entry("accepts its absence", "[]\n", nil),
	)

	Context("when a directive is malformed", func() {
		It("names the path, group and index in the error", func() {
			dir := confdir()
			write(dir, "base.yaml", "- type: file\n  path: .x\n  content: hi\n- type: bogus\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "base.yaml"),
				"group 'base'", "directive #1", "unknown directive type 'bogus'",
			))
		})
	})

	Context("when a group file fails to parse", func() {
		It("names the file in the typed error", func() {
			dir := confdir()
			write(dir, "a.yaml", "directives: nope\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "a.yaml"), "'directives' must be a list",
			))
		})
	})
})
