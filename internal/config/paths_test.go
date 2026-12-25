package config_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
)

// Empty env values are ignored like unset ones: both branches require
// absolute paths.
var (
	_ = Describe("Resolving the config directory", func() {
		Context("when XDG_CONFIG_HOME and HOME are both absolute", func() {
			It("prefers XDG_CONFIG_HOME", func() {
				xdg, home := GinkgoT().TempDir(), GinkgoT().TempDir()
				GinkgoT().Setenv("XDG_CONFIG_HOME", xdg)
				GinkgoT().Setenv("HOME", home)

				Expect(config.Dir()).To(Equal(filepath.Join(xdg, "keepakonf")))
			})
		})

		Context("when XDG_CONFIG_HOME is unset", func() {
			It("falls back to HOME/.config", func() {
				home := GinkgoT().TempDir()
				GinkgoT().Setenv("XDG_CONFIG_HOME", "")
				GinkgoT().Setenv("HOME", home)

				Expect(config.Dir()).To(Equal(filepath.Join(home, ".config", "keepakonf")))
			})
		})

		Context("when XDG_CONFIG_HOME is relative", func() {
			It("falls back to HOME/.config", func() {
				home := GinkgoT().TempDir()
				GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
				GinkgoT().Setenv("HOME", home)

				Expect(config.Dir()).To(Equal(filepath.Join(home, ".config", "keepakonf")))
			})
		})

		Context("when neither variable is usable", func() {
			It("returns ErrNoConfigDir", func() {
				GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
				GinkgoT().Setenv("HOME", "")

				Expect(config.Dir()).Error().To(MatchError(config.ErrNoConfigDir))
			})
		})
	})

	_ = Describe("Resolving the target home", func() {
		Context("when HOME is absolute", func() {
			It("returns HOME", func() {
				home := GinkgoT().TempDir()
				GinkgoT().Setenv("HOME", home)

				Expect(config.TargetHome()).To(Equal(home))
			})
		})

		Context("when HOME is unset or relative", func() {
			It("returns ErrNoTargetHome", func() {
				GinkgoT().Setenv("HOME", "relative/dir")

				Expect(config.TargetHome()).Error().To(MatchError(config.ErrNoTargetHome))
			})
		})
	})
)
