package config_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Loading keepakonf.yaml", func() {
	DescribeTable("when keepakonf.yaml is malformed",
		func(content, expected string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"), expected,
			))
		},
		Entry("rejects a list instead of a map", "- x\n", "expected a YAML map of tool settings"),
		Entry("rejects invalid YAML", "a: [unclosed\n", "invalid YAML"),
		Entry("rejects multiple documents", "a: 1\n---\nb: 2\n", "invalid YAML"),
		Entry("rejects non-map defaults", "defaults: nope\n", "'defaults:' must be a map"),
	)

	Context("when keepakonf.yaml has a non-string key", func() {
		It("reads it in its string form and warns", func() {
			dir := confdir()
			write(dir, "keepakonf.yaml", "1: x\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("unknown key '1'"))
		})
	})

	Context("when a default name is a non-string key", func() {
		It("reads it in its string form and warns it was never consumed", func() {
			dir := confdir()
			write(dir, "keepakonf.yaml", "defaults: {1: x}\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("default '1' was never consumed"))
		})
	})

	DescribeTable("when a reserved name is given as a default",
		func(name string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", "defaults: {"+name+": x}\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"),
				"'"+name+"' cannot be set as a default",
			))
		},
		Entry("rejects 'type'", "type"),
		Entry("rejects 'when'", "when"),
		Entry("rejects 'depends'", "depends"),
		Entry("rejects 'description'", "description"),
		Entry("rejects 'directives'", "directives"),
		Entry("rejects 'defaults'", "defaults"),
	)

	Context("when keepakonf.yaml has an unknown key", func() {
		It("warns but loads", func() {
			dir := confdir()
			write(dir, "keepakonf.yaml", "future_key: 1\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("unknown key 'future_key'"))
		})
	})

	Context("when remote is not a string", func() {
		It("warns but loads", func() {
			dir := confdir()
			write(dir, "keepakonf.yaml", "remote: 5\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("'remote' should be a string"))
		})
	})

	DescribeTable("for the remote key",
		func(remote string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", remote)

			_, warnings := loadOK(dir)
			Expect(warnings).NotTo(ContainSubstring("remote"))
		},
		Entry("accepts a string without warning", "remote: git@host:x\n"),
		Entry("accepts null without warning", "remote:\n"),
	)
})
