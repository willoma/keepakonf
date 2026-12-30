package runctx_test

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/runctx"
)

// unsetHomeSeam unsets KEEPAKONF_HOME for the spec and restores it after.
func unsetHomeSeam() {
	GinkgoHelper()

	old, had := os.LookupEnv("KEEPAKONF_HOME")

	if had {
		DeferCleanup(func() { Expect(os.Setenv("KEEPAKONF_HOME", old)).To(Succeed()) })
	} else {
		DeferCleanup(func() { Expect(os.Unsetenv("KEEPAKONF_HOME")).To(Succeed()) })
	}

	Expect(os.Unsetenv("KEEPAKONF_HOME")).To(Succeed())
}

var _ = Describe("Resolving the target home", func() {
	Context("when KEEPAKONF_HOME is absolute", func() {
		It("uses it", func() {
			home := GinkgoT().TempDir()
			GinkgoT().Setenv("KEEPAKONF_HOME", home)

			ctx, err := runctx.New(context.Background(), false)
			Expect(err).NotTo(HaveOccurred())

			Expect(ctx.Home).To(Equal(home))
		})
	})

	Context("when KEEPAKONF_HOME is unset", func() {
		It("resolves the effective account's home", func() {
			unsetHomeSeam()

			account, err := user.LookupId(strconv.Itoa(os.Geteuid()))
			Expect(err).NotTo(HaveOccurred())

			ctx, err := runctx.New(context.Background(), false)
			Expect(err).NotTo(HaveOccurred())

			Expect(ctx.Home).To(Equal(account.HomeDir))
		})
	})

	Context("when KEEPAKONF_HOME is relative", func() {
		It("returns ErrNoTargetHome", func() {
			GinkgoT().Setenv("KEEPAKONF_HOME", "relative/dir")

			ctx, err := runctx.New(context.Background(), false)
			Expect(ctx).To(BeNil())
			Expect(err).To(MatchError(runctx.ErrNoTargetHome))
		})
	})
})

var _ = Describe("Resolving the config directory", func() {
	Context("when XDG_CONFIG_HOME and the home are both absolute", func() {
		It("prefers XDG_CONFIG_HOME", func() {
			xdg, home := GinkgoT().TempDir(), GinkgoT().TempDir()
			GinkgoT().Setenv("XDG_CONFIG_HOME", xdg)
			GinkgoT().Setenv("KEEPAKONF_HOME", home)

			ctx, err := runctx.New(context.Background(), false)
			Expect(err).NotTo(HaveOccurred())

			Expect(ctx.Confdir).To(Equal(filepath.Join(xdg, "keepakonf")))
		})
	})

	Context("when XDG_CONFIG_HOME is unset", func() {
		It("falls back to home/.config", func() {
			home := GinkgoT().TempDir()
			GinkgoT().Setenv("XDG_CONFIG_HOME", "")
			GinkgoT().Setenv("KEEPAKONF_HOME", home)

			ctx, err := runctx.New(context.Background(), false)
			Expect(err).NotTo(HaveOccurred())

			Expect(ctx.Confdir).To(Equal(filepath.Join(home, ".config", "keepakonf")))
		})
	})

	Context("when XDG_CONFIG_HOME is relative", func() {
		It("falls back to home/.config", func() {
			home := GinkgoT().TempDir()
			GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
			GinkgoT().Setenv("KEEPAKONF_HOME", home)

			ctx, err := runctx.New(context.Background(), false)
			Expect(err).NotTo(HaveOccurred())

			Expect(ctx.Confdir).To(Equal(filepath.Join(home, ".config", "keepakonf")))
		})
	})

	Context("when no home is usable", func() {
		It("returns ErrNoTargetHome", func() {
			GinkgoT().Setenv("XDG_CONFIG_HOME", "relative/dir")
			GinkgoT().Setenv("KEEPAKONF_HOME", "relative/dir")

			ctx, err := runctx.New(context.Background(), false)
			Expect(ctx).To(BeNil())
			Expect(err).To(MatchError(runctx.ErrNoTargetHome))
		})
	})
})
