package config_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
)

// Empty env values are ignored like unset ones: both branches require
// absolute paths.
var _ = Describe("Dir", func() {
	It("prefers XDG_CONFIG_HOME over HOME", func() {
		xdg, home := GinkgoT().TempDir(), GinkgoT().TempDir()
		GinkgoT().Setenv("XDG_CONFIG_HOME", xdg)
		GinkgoT().Setenv("HOME", home)

		dir, err := config.Dir()
		Expect(err).NotTo(HaveOccurred())
		Expect(dir).To(Equal(filepath.Join(xdg, "keepakonf")))
	})

	It("falls back to HOME/.config when XDG_CONFIG_HOME is unset", func() {
		home := GinkgoT().TempDir()
		GinkgoT().Setenv("XDG_CONFIG_HOME", "")
		GinkgoT().Setenv("HOME", home)

		dir, err := config.Dir()
		Expect(err).NotTo(HaveOccurred())
		Expect(dir).To(Equal(filepath.Join(home, ".config", "keepakonf")))
	})

	It("ignores a relative XDG_CONFIG_HOME", func() {
		home := GinkgoT().TempDir()
		GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
		GinkgoT().Setenv("HOME", home)

		dir, err := config.Dir()
		Expect(err).NotTo(HaveOccurred())
		Expect(dir).To(Equal(filepath.Join(home, ".config", "keepakonf")))
	})

	It("errors when neither is usable", func() {
		GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
		GinkgoT().Setenv("HOME", "")

		_, err := config.Dir()
		Expect(err).To(MatchError(ContainSubstring("cannot locate the config directory")))
	})
})

var _ = Describe("TargetHome", func() {
	It("returns HOME when absolute", func() {
		home := GinkgoT().TempDir()
		GinkgoT().Setenv("HOME", home)

		dir, err := config.TargetHome()
		Expect(err).NotTo(HaveOccurred())
		Expect(dir).To(Equal(home))
	})

	It("errors when HOME is unset or relative", func() {
		GinkgoT().Setenv("HOME", "relative/dir")

		_, err := config.TargetHome()
		Expect(err).To(MatchError(ContainSubstring("cannot locate the target user's home")))
	})
})
