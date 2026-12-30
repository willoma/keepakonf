package client_test

import (
	"os"
	"path/filepath"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate/client"
)

// availableFunc returns a front-end availability predicate for the listed
// front-ends.
func availableFunc(available []client.Frontend) func(client.Frontend) bool {
	return func(frontend client.Frontend) bool {
		return slices.ContainsFunc(available, func(candidate client.Frontend) bool {
			return candidate.Program() == frontend.Program()
		})
	}
}

var _ = Describe("Deciding elevation", func() {
	DescribeTable("when the process is root",
		func(available []client.Frontend) {
			Expect(client.Pick(true, availableFunc(available))).To(
				Equal(client.Elevation{Kind: client.ElevationDirect}),
			)
		},
		Entry("spawns directly with no front-end", []client.Frontend{}),
		Entry("spawns directly with sudo available", []client.Frontend{client.Sudo}),
	)

	DescribeTable("when an unprivileged process probes front-ends",
		func(available []client.Frontend, expected client.Elevation) {
			Expect(client.Pick(false, availableFunc(available))).To(Equal(expected))
		},
		Entry("picks pkexec first when all are available",
			[]client.Frontend{client.Pkexec, client.Sudo, client.Doas, client.Run0},
			client.Elevation{Kind: client.ElevationVia, Frontend: client.Pkexec}),
		Entry("picks doas over run0",
			[]client.Frontend{client.Doas, client.Run0},
			client.Elevation{Kind: client.ElevationVia, Frontend: client.Doas}),
		Entry("picks run0 when it is the only one",
			[]client.Frontend{client.Run0},
			client.Elevation{Kind: client.ElevationVia, Frontend: client.Run0}),
		Entry("is unavailable when nothing is found",
			nil,
			client.Elevation{Kind: client.ElevationUnavailable}),
	)
})

var _ = Describe("Probing PATH", func() {
	Context("when an executable front-end is on PATH", func() {
		It("finds it by name and as the first available", func() {
			dir := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\n"), 0o755)).To(Succeed())
			GinkgoT().Setenv("PATH", dir)

			Expect(client.OnPath("sudo")).To(BeTrue())
			Expect(client.OnPath("pkexec")).To(BeFalse())

			frontend, found := client.FirstOnPath()
			Expect(found).To(BeTrue())
			Expect(frontend).To(Equal(client.Sudo))
		})
	})

	Context("when the entry is not executable", func() {
		It("ignores a plain file", func() {
			dir := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(dir, "sudo"), []byte("#!/bin/sh\n"), 0o644)).To(Succeed())
			GinkgoT().Setenv("PATH", dir)

			Expect(client.OnPath("sudo")).To(BeFalse())
		})

		It("ignores a directory", func() {
			dir := GinkgoT().TempDir()
			Expect(os.Mkdir(filepath.Join(dir, "sudo"), 0o755)).To(Succeed())
			GinkgoT().Setenv("PATH", dir)

			Expect(client.OnPath("sudo")).To(BeFalse())
		})
	})
})
