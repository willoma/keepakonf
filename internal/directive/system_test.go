package directive_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
)

var _ = Describe("Computing a system file directive's elevation needs", func() {
	It("needs elevation to apply but not to check a readable target", func() {
		target := filepath.Join(GinkgoT().TempDir(), "readable")
		Expect(os.WriteFile(target, []byte("hi"), 0o644)).To(Succeed())

		parsed, err := parseFile("path: " + target + "\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Needs(testContext(""))).To(Equal(elevate.Needs{Apply: true}))
	})

	It("needs elevation to apply but not to check a missing target", func() {
		target := filepath.Join(GinkgoT().TempDir(), "missing")

		parsed, err := parseFile("path: " + target + "\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Needs(testContext(""))).To(Equal(elevate.Needs{Apply: true}))
	})

	Context("when the target's read is restricted", func() {
		BeforeEach(func() {
			if os.Geteuid() == 0 {
				Skip("permission checks don't hold as root")
			}
		})

		It("needs elevation to check and to apply", func() {
			target := filepath.Join(GinkgoT().TempDir(), "locked")
			Expect(os.WriteFile(target, []byte("hi"), 0o600)).To(Succeed())
			Expect(os.Chmod(target, 0o000)).To(Succeed())

			parsed, err := parseFile("path: " + target + "\ncontent: hi\n")
			Expect(err).NotTo(HaveOccurred())

			Expect(parsed.Needs(testContext(""))).To(Equal(elevate.Needs{Check: true, Apply: true}))
		})
	})

	It("needs no elevation for a home target", func() {
		parsed, err := parseFile("path: .x\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Needs(testContext(GinkgoT().TempDir()))).To(Equal(elevate.Needs{}))
	})

	It("checks a system target through the system", func() {
		home := GinkgoT().TempDir()
		target := filepath.Join(home, "etc", "missing")

		parsed, err := parseFile("path: " + target + "\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		ctx := testContext(home)
		DeferCleanup(ctx.System.Close)

		Expect(parsed.Check(ctx)).To(And(
			BeAssignableToTypeOf(directive.Drifted{}),
			HaveField("Summary", Equal("missing")),
		))
	})
})
