package runctx_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/runctx"
)

var _ = Describe("Gathering context vars from explicit paths", func() {
	var dir string

	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		Expect(os.WriteFile(path, []byte(content), 0o644)).To(Succeed())

		return path
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
	})

	Context("when os-release holds quoted values", func() {
		It("reads the keys, stripping the quotes", func() {
			osRelease := write("os-release", "NAME=\"Arch Linux\"\nID=arch\nVERSION_ID=2025.11\nVERSION_CODENAME=\"rolling\"\n")

			ctx := runctx.NewFrom(context.Background(), "", "", "missing", osRelease)

			Expect(varOf(ctx, "distrib")).To(Equal("arch"))
			Expect(varOf(ctx, "version")).To(Equal("2025.11"))
			Expect(varOf(ctx, "codename")).To(Equal("rolling"))
		})
	})

	Context("when the first os-release file lacks a key", func() {
		It("falls back to the next file", func() {
			first := write("os-release", "NAME=Foo\n")
			second := write("os-release2", "ID=debian\n")

			ctx := runctx.NewFrom(context.Background(), "", "", "missing", first, second)

			Expect(varOf(ctx, "distrib")).To(Equal("debian"))
		})
	})

	Context("when an os-release file is missing", func() {
		It("moves on to the next", func() {
			second := write("os-release2", "ID=debian\n")

			ctx := runctx.NewFrom(context.Background(), "", "", "missing", filepath.Join(dir, "absent"), second)

			Expect(varOf(ctx, "distrib")).To(Equal("debian"))
		})
	})

	Context("when ID_LIKE is absent", func() {
		It("falls back to ID for family", func() {
			osRelease := write("os-release", "ID=arch\n")

			ctx := runctx.NewFrom(context.Background(), "", "", "missing", osRelease)

			Expect(varOf(ctx, "family")).To(Equal("arch"))
		})
	})

	Context("when ID_LIKE lists several families", func() {
		It("reports the list verbatim for family", func() {
			osRelease := write("os-release", "ID=ubuntu\nID_LIKE=\"debian rhel\"\n")

			ctx := runctx.NewFrom(context.Background(), "", "", "missing", osRelease)

			Expect(varOf(ctx, "family")).To(Equal("debian rhel"))
		})
	})

	Context("when the hostname file has trailing whitespace", func() {
		It("reads the hostname trimmed", func() {
			host := write("hostname", "desk\n")

			ctx := runctx.NewFrom(context.Background(), "", "", host, "missing")

			Expect(varOf(ctx, "hostname")).To(Equal("desk"))
		})
	})

	Context("when gathering the platform", func() {
		It("reports the runtime's os and arch", func() {
			ctx := runctx.NewFrom(context.Background(), "", "", "missing", "also-missing")

			Expect(varOf(ctx, "arch")).To(Equal(runtime.GOARCH))
			Expect(varOf(ctx, "os")).NotTo(BeEmpty())
		})
	})

	Context("when a var cannot be determined", func() {
		It("degrades to the empty string", func() {
			ctx := runctx.NewFrom(context.Background(), "", "", "missing", "also-missing")

			for _, name := range []string{"hostname", "distrib", "family", "version", "codename"} {
				value, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name+" is a known var")
				Expect(value).To(BeEmpty(), name+" should be undetermined")
			}
		})
	})

	Context("when a confdir is passed", func() {
		It("reports it as Confdir", func() {
			ctx := runctx.NewFrom(context.Background(), "", "/home/u/.config/keepakonf", "missing", "also-missing")

			Expect(ctx.Confdir).To(Equal("/home/u/.config/keepakonf"))
		})
	})
})

// varOf returns ctx's value for a known var, failing if unknown.
func varOf(ctx *runctx.Context, name string) string {
	GinkgoHelper()

	value, ok := ctx.Var(name)
	Expect(ok).To(BeTrue(), name)

	return value
}

// knownVars builds a Context with distinct values per var and the
// name → value map Var must accept for it.
func knownVars() (ctx *runctx.Context, known map[string]string) {
	known = map[string]string{
		"hostname": "h", "os": "o", "arch": "a", "distrib": "d",
		"family": "f", "version": "v", "codename": "c",
	}

	ctx = runctx.WithVars(context.Background(), "", "cfg", known)

	return ctx, known
}

var _ = Describe("Looking up a context var", func() {
	Context("when a known name is queried", func() {
		It("returns the field", func() {
			ctx, known := knownVars()

			for name, expected := range known {
				value, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name)
				Expect(value).To(Equal(expected), name)
			}
		})
	})

	Context("when the provided vars change after construction", func() {
		It("keeps the values it was built with", func() {
			provided := map[string]string{
				"hostname": "h", "os": "o", "arch": "a", "distrib": "d",
				"family": "f", "version": "v", "codename": "c",
			}
			ctx := runctx.WithVars(context.Background(), "", "cfg", provided)

			provided["hostname"] = "changed"

			Expect(varOf(ctx, "hostname")).To(Equal("h"))
		})
	})

	Context("when an unknown name is queried", func() {
		It("reports the name as unknown", func() {
			ctx := runctx.Context{}
			_, ok := ctx.Var("bogus")

			Expect(ok).To(BeFalse())
		})

		It("reports confdir as unknown — it is not a when var", func() {
			ctx, _ := knownVars()
			_, ok := ctx.Var("confdir")

			Expect(ok).To(BeFalse())
		})
	})

	Context("when listing the vars", func() {
		It("yields every var in display order", func() {
			ctx, _ := knownVars()

			var names []string

			for name, value := range ctx.Vars() {
				names = append(names, name)

				got, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name)
				Expect(got).To(Equal(value), name)
			}

			Expect(names).To(Equal([]string{
				"hostname", "os", "arch", "distrib", "family", "version", "codename",
			}))
		})
	})
})

var _ = Describe("Gathering context vars", func() {
	Context("when run on a real system", func() {
		It("returns a value for every var", func() {
			ctx, err := runctx.New(context.Background(), false)
			Expect(err).NotTo(HaveOccurred())

			for _, name := range []string{
				"hostname", "os", "arch", "distrib", "family", "version", "codename",
			} {
				_, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name)
			}
		})
	})
})
