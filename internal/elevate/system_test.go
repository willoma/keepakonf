package elevate_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
)

var _ = Describe("Executing system operations", func() {
	It("checks an unrestricted target locally while idle", func() {
		missing := filepath.Join(GinkgoT().TempDir(), "missing")
		system := elevate.NewSystem(false)

		defer system.Close()

		Expect(system.Check(fullCopy(missing))).To(And(
			HaveField("Status", Equal(fsops.Drifted)),
			HaveField("Summary", Equal("missing")),
		))
	})

	Context("when no elevation front-end is on PATH", func() {
		BeforeEach(func() {
			if os.Geteuid() == 0 {
				Skip("root spawns the helper directly")
			}

			GinkgoT().Setenv("PATH", GinkgoT().TempDir())
		})

		It("reports a restricted read as elevation unavailable", func() {
			path := filepath.Join(GinkgoT().TempDir(), "locked")
			Expect(os.WriteFile(path, []byte("x"), 0o600)).To(Succeed())
			Expect(os.Chmod(path, 0o000)).To(Succeed())

			operation := fullCopy(path)
			system := elevate.NewSystem(false)
			system.Preflight([]elevate.SysOp{operation}, false)

			defer system.Close()

			Expect(system.Check(operation)).To(And(
				HaveField("Status", Equal(fsops.Failed)),
				HaveField("Summary", And(
					ContainSubstring("elevation unavailable"),
					ContainSubstring("sudo keepakonf"),
				)),
			))
		})

		It("reports an apply as not applied", func() {
			op := fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"))
			system := elevate.NewSystem(false)

			defer system.Close()

			Expect(system.Apply(op)).To(MatchError(And(
				ContainSubstring("not applied: elevation unavailable"),
				ContainSubstring("sudo keepakonf"),
			)))
		})
	})
})
