package e2e_test

import (
	"io/fs"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/fsops"
)

var _ = Describe("Spawning the system helper", func() {
	It("round-trips through a direct helper", func() {
		target := filepath.Join(GinkgoT().TempDir(), "nested", "motd")
		operation := fullCopy(target, "v", new(fs.FileMode(0o644)))

		helper, err := elevate.SpawnWith(
			binPath, elevate.Elevation{Kind: elevate.ElevationDirect}, false,
		)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(helper.Close)

		verdict, err := helper.Check(operation)
		Expect(err).NotTo(HaveOccurred())
		Expect(verdict).To(HaveField("Status", Equal(fsops.Drifted)))

		applyErr, err := helper.Apply(operation)
		Expect(err).NotTo(HaveOccurred())
		Expect(applyErr).To(BeEmpty())

		verdict, err = helper.Check(operation)
		Expect(err).NotTo(HaveOccurred())
		Expect(verdict).To(HaveField("Status", Equal(fsops.Conforms)))
	})

	It("fails to spawn when elevation is unavailable", func() {
		_, err := elevate.SpawnWith(
			binPath, elevate.Elevation{Kind: elevate.ElevationUnavailable}, false,
		)
		Expect(err).To(MatchError(ContainSubstring("no elevation front-end on PATH")))
	})

	It("invokes the front-end with fail-fast flags when non-interactive", func() {
		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		helper, err := elevate.SpawnWith(
			binPath,
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Sudo},
			false,
		)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(helper.Close)

		operation := fullCopy(filepath.Join(GinkgoT().TempDir(), "x"), "v", nil)

		verdict, err := helper.Check(operation)
		Expect(err).NotTo(HaveOccurred())
		Expect(verdict).To(HaveField("Status", Equal(fsops.Drifted)))

		Expect(os.ReadFile(filepath.Join(fakes, "argv.log"))).To(
			Equal([]byte("-n\n" + binPath + "\n" + elevate.HelperArg + "\n")),
		)
	})

	It("invokes the front-end without fail-fast flags when interactive", func() {
		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		helper, err := elevate.SpawnWith(
			binPath,
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Sudo},
			true,
		)
		Expect(err).NotTo(HaveOccurred())
		helper.Close()

		Expect(os.ReadFile(filepath.Join(fakes, "argv.log"))).To(
			Equal([]byte(binPath + "\n" + elevate.HelperArg + "\n")),
		)
	})

	It("offers a best-effort policy install on a pkexec spawn", func() {
		fakes := fakeFrontendDir("pkexec")
		GinkgoT().Setenv("PATH", fakes)

		sysroot := GinkgoT().TempDir()
		GinkgoT().Setenv("KEEPAKONF_SYSROOT", sysroot)

		helper, err := elevate.SpawnWith(
			binPath,
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Pkexec},
			false,
		)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(helper.Close)

		policy := filepath.Join(sysroot, "usr", "share", "polkit-1", "actions",
			"io.github.willoma.keepakonf.helper.policy")
		Expect(policy).To(BeAnExistingFile())

		operation := fullCopy(filepath.Join(GinkgoT().TempDir(), "x"), "v", nil)

		verdict, err := helper.Check(operation)
		Expect(err).NotTo(HaveOccurred())
		Expect(verdict).To(HaveField("Status", Equal(fsops.Drifted)))

		Expect(os.ReadFile(filepath.Join(fakes, "argv.log"))).To(
			Equal([]byte("--disable-internal-agent\n" + binPath + "\n" + elevate.HelperArg + "\n")),
		)
	})

	It("surfaces a front-end failure as a clean error", func() {
		fakes := GinkgoT().TempDir()
		Expect(os.WriteFile(
			filepath.Join(fakes, "sudo"), []byte("#!/bin/sh\nexit 127\n"), 0o755,
		)).To(Succeed())
		GinkgoT().Setenv("PATH", fakes)

		helper, err := elevate.SpawnWith(
			binPath,
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Sudo},
			false,
		)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(helper.Close)

		_, err = helper.Check(fullCopy("/whatever", "", nil))
		Expect(err).To(HaveOccurred())
	})
})
