package config_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Ordering groups", func() {
	Context("when groups depend on each other", func() {
		It("orders them by depends with an alphabetical tiebreak", func() {
			dir := confdir()
			write(dir, "desk.yaml", "depends: base\ndirectives: []\n")
			write(dir, "aaa.yaml", "depends: base\ndirectives: []\n")
			write(dir, "base.yaml", "[]\n")

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", HaveExactElements(
				HaveField("Name", Equal("base")),
				HaveField("Name", Equal("aaa")),
				HaveField("Name", Equal("desk")),
			)))
		})
	})

	Context("when a depends entry names an unknown group", func() {
		It("fails, naming the group", func() {
			dir := confdir()
			write(dir, "a.yaml", "depends: nope\ndirectives: []\n")

			Expect(load(dir)).Error().To(beLoadError(
				"", "group 'a': unknown dependency 'nope'",
			))
		})
	})

	Context("when groups depend cyclically", func() {
		It("fails, naming the cycle", func() {
			dir := confdir()
			write(dir, "a.yaml", "depends: b\n")
			write(dir, "b.yaml", "depends: a\n")

			Expect(load(dir)).Error().To(beLoadError(
				"", "dependency cycle involving group(s): a, b",
			))
		})
	})

	Context("when a group depends on itself", func() {
		It("fails as a cycle", func() {
			dir := confdir()
			write(dir, "a.yaml", "depends: a\n")

			Expect(load(dir)).Error().To(beLoadError("", "cycle"))
		})
	})
})
