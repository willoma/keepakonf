package runctx_test

import (
	"context"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/runctx"
)

var _ = Describe("Resolving the config directory", func() {
	Context("when XDG_CONFIG_HOME and HOME are both absolute", func() {
		It("prefers XDG_CONFIG_HOME", func() {
			xdg, home := GinkgoT().TempDir(), GinkgoT().TempDir()
			GinkgoT().Setenv("XDG_CONFIG_HOME", xdg)
			GinkgoT().Setenv("HOME", home)

			ctx := runctx.New(context.Background())

			Expect(ctx.Confdir).To(Equal(filepath.Join(xdg, "keepakonf")))
		})
	})

	Context("when XDG_CONFIG_HOME is unset", func() {
		It("falls back to HOME/.config", func() {
			home := GinkgoT().TempDir()
			GinkgoT().Setenv("XDG_CONFIG_HOME", "")
			GinkgoT().Setenv("HOME", home)

			ctx := runctx.New(context.Background())

			Expect(ctx.Confdir).To(Equal(filepath.Join(home, ".config", "keepakonf")))
		})
	})

	Context("when XDG_CONFIG_HOME is relative", func() {
		It("falls back to HOME/.config", func() {
			home := GinkgoT().TempDir()
			GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
			GinkgoT().Setenv("HOME", home)

			ctx := runctx.New(context.Background())

			Expect(ctx.Confdir).To(Equal(filepath.Join(home, ".config", "keepakonf")))
		})
	})

	Context("when neither variable is usable", func() {
		It("leaves confdir empty", func() {
			GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
			GinkgoT().Setenv("HOME", "")

			ctx := runctx.New(context.Background())

			Expect(ctx.Confdir).To(BeEmpty())
		})
	})
})
