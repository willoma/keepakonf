package config_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
)

var _ = Describe("Resolving the target home", func() {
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
