package config_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
)

var _ = Describe("Selecting groups", func() {
	// selected returns the selected group names, failing on error.
	selected := func(cfg *config.Config, patterns ...string) []string {
		GinkgoHelper()

		groups, err := cfg.Select(patterns)
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(groups))
		for _, group := range groups {
			names = append(names, group.Name)
		}

		return names
	}

	Context("when no pattern is given", func() {
		It("selects every group in run order", func() {
			dir := confdir()
			write(dir, "b.yaml", "depends: a\n")
			write(dir, "a.yaml", "[]\n")
			write(dir, "c.yaml", "[]\n")

			cfg, _ := loadOK(dir)

			Expect(selected(cfg)).To(Equal([]string{"a", "b", "c"}))
		})
	})

	Context("when a pattern names a group in another case", func() {
		It("matches case-insensitively", func() {
			dir := confdir()
			write(dir, "gtk.yaml", "[]\n")
			write(dir, "other.yaml", "[]\n")

			cfg, _ := loadOK(dir)

			Expect(selected(cfg, "GTK")).To(Equal([]string{"gtk"}))
		})
	})

	DescribeTable("when a pattern is a glob",
		func(pattern string, expected []string) {
			dir := confdir()
			for _, name := range []string{"desktop", "dev", "base", "dotfiles"} {
				write(dir, name+".yaml", "[]\n")
			}

			cfg, _ := loadOK(dir)

			Expect(selected(cfg, pattern)).To(Equal(expected))
		},
		Entry("matches a trailing star", "desk*", []string{"desktop"}),
		Entry("matches a single character", "de?", []string{"dev"}),
		Entry("matches a character class", "[dg]e*", []string{"desktop", "dev"}),
	)

	Context("when a selected group depends on others", func() {
		It("pulls the depends chain in dependency order", func() {
			dir := confdir()
			write(dir, "desk.yaml", "depends: mid\n")
			write(dir, "mid.yaml", "depends: base\n")
			write(dir, "base.yaml", "[]\n")
			write(dir, "other.yaml", "[]\n")

			cfg, _ := loadOK(dir)

			Expect(selected(cfg, "desk")).To(Equal([]string{"base", "mid", "desk"}))
		})
	})

	Context("when patterns are repeated", func() {
		It("unions their matches", func() {
			dir := confdir()
			write(dir, "a.yaml", "[]\n")
			write(dir, "b.yaml", "[]\n")
			write(dir, "c.yaml", "[]\n")

			cfg, _ := loadOK(dir)

			Expect(selected(cfg, "a", "c")).To(Equal([]string{"a", "c"}))
		})
	})

	Context("when a pattern matches no group", func() {
		It("fails as a config error naming the pattern", func() {
			dir := confdir()
			write(dir, "base.yaml", "[]\n")

			cfg, _ := loadOK(dir)

			Expect(
				cfg.Select([]string{"desktop"}),
			).Error().To(beLoadError("", "no group matches 'desktop'"))
		})
	})

	Context("when a pattern is malformed", func() {
		It("fails as a config error naming the pattern", func() {
			dir := confdir()
			write(dir, "base.yaml", "[]\n")

			cfg, _ := loadOK(dir)

			Expect(
				cfg.Select([]string{"["}),
			).Error().To(beLoadError("", "invalid group pattern '['"))
		})
	})
})
