package client_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/elevate/client"
	"github.com/willoma/keepakonf/internal/fsops"
)

// fullCopy builds a full-copy op writing "x" at path.
func fullCopy(path string) elevate.SysOp {
	return elevate.SysOp{
		Kind:    elevate.FullCopy,
		Path:    path,
		Content: []byte("x"),
	}
}

var _ = Describe("Executing system operations", func() {
	It("reports cancellation without spawning a helper", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		system := client.NewSystem(false)
		defer system.Close()

		Expect(system.Check(ctx, fullCopy(filepath.Join(GinkgoT().TempDir(), "missing")))).To(And(
			HaveField("Status", Equal(fsops.Failed)),
			HaveField("Summary", Equal("context canceled")),
		))
		Expect(system.Apply(ctx, fullCopy(filepath.Join(GinkgoT().TempDir(), "missing")), nil)).To(
			MatchError(context.Canceled),
		)
	})

	It("checks an unrestricted target locally while idle", func() {
		missing := filepath.Join(GinkgoT().TempDir(), "missing")
		system := client.NewSystem(false)

		defer system.Close()

		Expect(system.Check(context.Background(), fullCopy(missing))).To(And(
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
			system := client.NewSystem(false)
			system.Start(context.Background())

			defer system.Close()

			Expect(system.Check(context.Background(), operation)).To(And(
				HaveField("Status", Equal(fsops.Failed)),
				HaveField("Summary", And(
					ContainSubstring("elevation unavailable"),
					ContainSubstring("sudo keepakonf"),
				)),
			))
		})

		It("reports an apply as not applied", func() {
			op := fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"))
			system := client.NewSystem(false)

			defer system.Close()

			Expect(system.Apply(context.Background(), op, nil)).To(MatchError(And(
				ContainSubstring("not applied: elevation unavailable"),
				ContainSubstring("sudo keepakonf"),
			)))
		})
	})
})
