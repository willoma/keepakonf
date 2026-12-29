package directive_test

import (
	"io/fs"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
)

var _ = Describe("Routing a system file directive", func() {
	It("declares a full-copy op for a system target", func() {
		parsed, err := parseFile("path: /etc/fstab\ncontent: hi\nmode: \"600\"\n")
		Expect(err).NotTo(HaveOccurred())

		mode := fs.FileMode(0o600)
		Expect(parsed.SystemOps(directive.Env{})).To(Equal([]elevate.SysOp{{
			Kind:    elevate.FullCopy,
			Path:    "/etc/fstab",
			Content: []byte("hi"),
			Mode:    &mode,
		}}))
	})

	It("declares no system ops for a home target", func() {
		parsed, err := parseFile("path: .x\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.SystemOps(directive.Env{Home: GinkgoT().TempDir()})).To(BeEmpty())
	})

	It("checks a system target through the system", func() {
		home := GinkgoT().TempDir()
		target := filepath.Join(home, "etc", "missing")

		parsed, err := parseFile("path: " + target + "\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		system := elevate.Preflight(nil, false, false)
		DeferCleanup(system.Close)

		Expect(parsed.Check(directive.Env{Home: home, System: system})).To(And(
			BeAssignableToTypeOf(directive.Drifted{}),
			HaveField("Summary", Equal("missing")),
		))
	})
})
