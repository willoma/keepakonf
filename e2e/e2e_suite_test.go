// Package e2e drives the real keepakonf binary as a subprocess, the way
// rust/tests does — the binary is built once per run and every spec
// spawns sessions against it.
package e2e_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

//nolint:gochecknoglobals // gexec builds once in BeforeSuite; the path is shared suite state
var binPath string

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "e2e suite")
}

var _ = BeforeSuite(func() {
	var err error

	// Stamp a real version so keepakonf.yaml's `version:` compares —
	// unversioned builds ("dev") can never warn about a newer stamp.
	binPath, err = gexec.Build("github.com/willoma/keepakonf/cmd/keepakonf",
		"-ldflags", "-X github.com/willoma/keepakonf/internal/version.Version=0.0.5")

	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	gexec.CleanupBuildArtifacts()
})
