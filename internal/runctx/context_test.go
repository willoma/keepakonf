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

			ctx := runctx.NewFrom(context.Background(), "", "missing", osRelease)

			Expect(ctx).To(And(
				HaveField("Distrib", Equal("arch")),
				HaveField("Version", Equal("2025.11")),
				HaveField("Codename", Equal("rolling")),
			))
		})
	})

	Context("when the first os-release file lacks a key", func() {
		It("falls back to the next file", func() {
			first := write("os-release", "NAME=Foo\n")
			second := write("os-release2", "ID=debian\n")

			ctx := runctx.NewFrom(context.Background(), "", "missing", first, second)

			Expect(ctx.Distrib).To(Equal("debian"))
		})
	})

	Context("when an os-release file is missing", func() {
		It("moves on to the next", func() {
			second := write("os-release2", "ID=debian\n")

			ctx := runctx.NewFrom(context.Background(), "", "missing", filepath.Join(dir, "absent"), second)

			Expect(ctx.Distrib).To(Equal("debian"))
		})
	})

	Context("when ID_LIKE is absent", func() {
		It("falls back to ID for family", func() {
			osRelease := write("os-release", "ID=arch\n")

			ctx := runctx.NewFrom(context.Background(), "", "missing", osRelease)

			Expect(ctx.Family).To(Equal("arch"))
		})
	})

	Context("when ID_LIKE lists several families", func() {
		It("reports the list verbatim for family", func() {
			osRelease := write("os-release", "ID=ubuntu\nID_LIKE=\"debian rhel\"\n")

			ctx := runctx.NewFrom(context.Background(), "", "missing", osRelease)

			Expect(ctx.Family).To(Equal("debian rhel"))
		})
	})

	Context("when the hostname file has trailing whitespace", func() {
		It("reads the hostname trimmed", func() {
			host := write("hostname", "desk\n")

			ctx := runctx.NewFrom(context.Background(), "", host, "missing")

			Expect(ctx.Hostname).To(Equal("desk"))
		})
	})

	Context("when gathering the platform", func() {
		It("reports the runtime's os and arch", func() {
			ctx := runctx.NewFrom(context.Background(), "", "missing", "also-missing")

			Expect(ctx).To(And(
				HaveField("Arch", Equal(runtime.GOARCH)),
				HaveField("Os", Not(BeEmpty())),
			))
		})
	})

	Context("when a var cannot be determined", func() {
		It("degrades to the empty string", func() {
			ctx := runctx.NewFrom(context.Background(), "", "missing", "also-missing")

			for _, name := range []string{"hostname", "distrib", "family", "version", "codename"} {
				value, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name+" is a known var")
				Expect(value).To(BeEmpty(), name+" should be undetermined")
			}
		})
	})

	Context("when a confdir is passed", func() {
		It("reports it as confdir", func() {
			ctx := runctx.NewFrom(context.Background(), "/home/u/.config/keepakonf", "missing", "also-missing")

			Expect(ctx.Confdir).To(Equal("/home/u/.config/keepakonf"))
		})
	})
})

// knownVars builds a Context with distinct values per field and the
// name → value map Var must accept for it.
func knownVars() (ctx *runctx.Context, known map[string]string) {
	ctx = &runctx.Context{
		Hostname: "h", Os: "o", Arch: "a", Distrib: "d", Family: "f",
		Version: "v", Codename: "c", Confdir: "cfg",
	}

	known = map[string]string{
		"hostname": "h", "os": "o", "arch": "a", "distrib": "d",
		"family": "f", "version": "v", "codename": "c", "confdir": "cfg",
	}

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

	Context("when an unknown name is queried", func() {
		It("reports the name as unknown", func() {
			ctx := runctx.Context{}
			_, ok := ctx.Var("bogus")

			Expect(ok).To(BeFalse())
		})
	})

	Context("when listing the var names", func() {
		It("matches the set Var accepts", func() {
			ctx, known := knownVars()
			names := runctx.Names()

			Expect(names).To(HaveLen(len(known)))

			for name := range known {
				Expect(names).To(ContainElement(name))
			}

			for _, name := range names {
				_, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name)
			}
		})
	})
})

var _ = Describe("Gathering context vars", func() {
	Context("when run on a real system", func() {
		It("returns a value for every var", func() {
			ctx := runctx.New(context.Background())

			for _, name := range []string{
				"hostname", "os", "arch", "distrib", "family", "version", "codename", "confdir",
			} {
				_, ok := ctx.Var(name)
				Expect(ok).To(BeTrue(), name)
			}
		})
	})
})

var _ = Describe("Carrying cancellation in the run context", func() {
	It("forwards cancellation from the base context", func() {
		base, cancel := context.WithCancel(context.Background())
		ctx := runctx.NewFrom(base, "/cfg", "missing", "also-missing")

		Expect(ctx.Err()).NotTo(HaveOccurred())

		cancel()

		Expect(ctx.Done()).To(BeClosed())
		Expect(ctx.Err()).To(MatchError(context.Canceled))
	})

	It("forwards values from the base context", func() {
		type key struct{}

		base := context.WithValue(context.Background(), key{}, "v")
		ctx := runctx.NewFrom(base, "/cfg", "missing", "also-missing")

		Expect(ctx.Value(key{})).To(Equal("v"))
	})

	It("behaves as a background context when zero", func() {
		var ctx runctx.Context

		Expect(ctx.Err()).NotTo(HaveOccurred())
		Expect(ctx.Done()).To(BeNil())
	})
})
