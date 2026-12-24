package contextvars_test

import (
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/contextvars"
)

var _ = Describe("GatherFrom", func() {
	var dir string

	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		Expect(os.WriteFile(path, []byte(content), 0o644)).To(Succeed())

		return path
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
	})

	It("reads os-release keys, stripping quotes", func() {
		osRelease := write("os-release", "NAME=\"Arch Linux\"\nID=arch\nVERSION_ID=2025.11\nVERSION_CODENAME=\"rolling\"\n")

		ctx := contextvars.GatherFrom("missing", osRelease)

		Expect(&ctx).To(And(
			HaveField("Distrib", Equal("arch")),
			HaveField("Version", Equal("2025.11")),
			HaveField("Codename", Equal("rolling")),
		))
	})

	It("falls back to the next os-release file when the first lacks the key", func() {
		first := write("os-release", "NAME=Foo\n")
		second := write("os-release2", "ID=debian\n")

		ctx := contextvars.GatherFrom("missing", first, second)

		Expect(ctx.Distrib).To(Equal("debian"))
	})

	It("skips a missing os-release file entirely", func() {
		second := write("os-release2", "ID=debian\n")

		ctx := contextvars.GatherFrom("missing", filepath.Join(dir, "absent"), second)

		Expect(ctx.Distrib).To(Equal("debian"))
	})

	It("falls back to ID for family when ID_LIKE is absent", func() {
		osRelease := write("os-release", "ID=arch\n")

		ctx := contextvars.GatherFrom("missing", osRelease)

		Expect(ctx.Family).To(Equal("arch"))
	})

	It("uses ID_LIKE verbatim for family, including multi-value lists", func() {
		osRelease := write("os-release", "ID=ubuntu\nID_LIKE=\"debian rhel\"\n")

		ctx := contextvars.GatherFrom("missing", osRelease)

		Expect(ctx.Family).To(Equal("debian rhel"))
	})

	It("reads the hostname and trims whitespace", func() {
		host := write("hostname", "desk\n")

		ctx := contextvars.GatherFrom(host, "missing")

		Expect(ctx.Hostname).To(Equal("desk"))
	})

	It("reports the platform and architecture from the runtime", func() {
		ctx := contextvars.GatherFrom("missing", "also-missing")

		Expect(&ctx).To(And(
			HaveField("Arch", Equal(runtime.GOARCH)),
			HaveField("Os", Not(BeEmpty())),
		))
	})

	It("degrades undeterminable values to the empty string", func() {
		ctx := contextvars.GatherFrom("missing", "also-missing")

		for _, name := range []string{"hostname", "distrib", "family", "version", "codename"} {
			value, ok := ctx.Var(name)
			Expect(ok).To(BeTrue(), name+" is a known var")
			Expect(value).To(BeEmpty(), name+" should be undetermined")
		}
	})
})

var _ = Describe("Var", func() {
	It("returns each field by name", func() {
		ctx := contextvars.Context{
			Hostname: "h", Os: "o", Arch: "a", Distrib: "d", Family: "f",
			Version: "v", Codename: "c", Confdir: "cfg",
		}

		for name, expected := range map[string]string{
			"hostname": "h", "os": "o", "arch": "a", "distrib": "d",
			"family": "f", "version": "v", "codename": "c", "confdir": "cfg",
		} {
			value, ok := ctx.Var(name)
			Expect(ok).To(BeTrue(), name)
			Expect(value).To(Equal(expected), name)
		}
	})

	It("reports unknown var names", func() {
		ctx := contextvars.Context{}
		_, ok := ctx.Var("bogus")

		Expect(ok).To(BeFalse())
	})
})

var _ = Describe("Gather", func() {
	It("returns a value for every var on a real system", func() {
		ctx := contextvars.Gather()

		for _, name := range []string{
			"hostname", "os", "arch", "distrib", "family", "version", "codename", "confdir",
		} {
			_, ok := ctx.Var(name)
			Expect(ok).To(BeTrue(), name)
		}
	})
})
