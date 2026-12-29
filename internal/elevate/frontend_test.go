package elevate_test

import (
	"os"
	"path/filepath"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
)

// availableFunc returns a front-end availability predicate for the listed
// front-ends.
func availableFunc(available []elevate.Frontend) func(elevate.Frontend) bool {
	return func(frontend elevate.Frontend) bool {
		return slices.Contains(available, frontend)
	}
}

var _ = Describe("Deciding elevation", func() {
	DescribeTable("when the process is root",
		func(available []elevate.Frontend) {
			Expect(elevate.Pick(true, availableFunc(available))).To(
				Equal(elevate.Elevation{Kind: elevate.ElevationDirect}),
			)
		},
		Entry("spawns directly with no front-end", []elevate.Frontend{}),
		Entry("spawns directly with sudo available", []elevate.Frontend{elevate.Sudo}),
	)

	DescribeTable("when an unprivileged process probes front-ends",
		func(available []elevate.Frontend, expected elevate.Elevation) {
			Expect(elevate.Pick(false, availableFunc(available))).To(Equal(expected))
		},
		Entry("picks pkexec first when all are available",
			[]elevate.Frontend{elevate.Pkexec, elevate.Sudo, elevate.Doas, elevate.Run0},
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Pkexec}),
		Entry("picks doas over run0",
			[]elevate.Frontend{elevate.Doas, elevate.Run0},
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Doas}),
		Entry("picks run0 when it is the only one",
			[]elevate.Frontend{elevate.Run0},
			elevate.Elevation{Kind: elevate.ElevationVia, Frontend: elevate.Run0}),
		Entry("is unavailable when nothing is found",
			nil,
			elevate.Elevation{Kind: elevate.ElevationUnavailable}),
	)
})

var _ = Describe("Probing PATH", func() {
	Context("when an executable front-end is on PATH", func() {
		It("finds it by name and as the first available", func() {
			dir := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\n"), 0o755)).To(Succeed())
			GinkgoT().Setenv("PATH", dir)

			Expect(elevate.OnPath("sudo")).To(BeTrue())
			Expect(elevate.OnPath("pkexec")).To(BeFalse())

			frontend, found := elevate.FirstOnPath()
			Expect(found).To(BeTrue())
			Expect(frontend).To(Equal(elevate.Sudo))
		})
	})

	Context("when the entry is not executable", func() {
		It("ignores a plain file", func() {
			dir := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\n"), 0o644)).To(Succeed())
			GinkgoT().Setenv("PATH", dir)

			Expect(elevate.OnPath("sudo")).To(BeFalse())
		})

		It("ignores a directory", func() {
			dir := GinkgoT().TempDir()
			Expect(os.Mkdir(filepath.Join(dir, "sudo"), 0o755)).To(Succeed())
			GinkgoT().Setenv("PATH", dir)

			Expect(elevate.OnPath("sudo")).To(BeFalse())
		})
	})
})
