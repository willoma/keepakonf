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
		Entry("rejects a scalar", "nope\n", "expected a list of directives or a map"),
		Entry("rejects non-list directives", "directives: nope\n", "'directives' must be a list"),
		Entry("rejects invalid YAML", "- [unclosed\n", "invalid YAML"),
		Entry("rejects a reserved default name", "type: file\n", "cannot be set as a default"),
	)

	Context("when a group file is empty", func() {
		It("loads an empty group", func() {
			dir := confdir()
			write(dir, "a.yaml", "")

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", HaveExactElements(
				And(
					HaveField("Name", Equal("a")),
					HaveField("Directives", BeEmpty()),
				),
			)))
		})
	})

	Context("when a group file has a non-string key", func() {
		It("reads it as a default argument name and warns it was never consumed", func() {
			dir := confdir()
			write(dir, "a.yaml", "1: x\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("default '1' was never consumed"))
		})
	})

	Context("when a group file has a non-string description", func() {
		It("reads it in its string form", func() {
			dir := confdir()
			write(dir, "a.yaml", "description: 5\n")

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", HaveExactElements(
				HaveField("Description", Equal("5")),
			)))
		})
	})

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

			cfg, warnings := loadOK(dir)

			// a runs first — b depends on it
			Expect(cfg).To(HaveField("Groups", HaveExactElements(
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
			Expect(warnings).To(ContainSubstring("default 'user' was never consumed"))
		})
	})

	DescribeTable("when a group's when condition is malformed",
		func(content, expected string) {
			dir := confdir()
			write(dir, "a.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "a.yaml"), "group 'a'", expected,
			))
		},
		Entry("rejects a scalar", "when: hostname\ndirectives: []\n", "'when' must be a map or a list of maps"),
	)

	Context("when a group condition names an unknown var", func() {
		It("warns, naming the group, and keeps the condition", func() {
			dir := confdir()
			write(dir, "a.yaml", "when: {hostnam: x}\ndirectives: []\n")

			cfg, warnings := loadOK(dir)

			Expect(warnings).To(ContainSubstring(
				filepath.Join(dir, "a.yaml") + " (group 'a'): unknown context var 'hostnam' in 'when'",
			))
			Expect(cfg.Groups[0].When).NotTo(BeNil())
		})
	})

	Context("when a directive condition names an unknown var", func() {
		It("warns, naming the directive index", func() {
			dir := confdir()
			write(dir, "a.yaml", "- type: file\n  path: .x\n  content: hi\n  when: {hostnam: x}\n")

			_, warnings := loadOK(dir)

			Expect(warnings).To(ContainSubstring(
				filepath.Join(dir, "a.yaml") + " (group 'a'): directive #0: unknown context var 'hostnam' in 'when'",
			))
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

	DescribeTable("when a depends entry is a non-string value",
		func(depends string) {
			dir := confdir()
			write(dir, "5.yaml", "[]\n")
			write(dir, "a.yaml", depends)

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", HaveExactElements(
				HaveField("Name", Equal("5")),
				HaveField("Name", Equal("a")),
			)))
		},
		Entry("reads a number name in its string form", "depends: 5\n"),
		Entry("reads a number entry in its string form", "depends: [5]\n"),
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
