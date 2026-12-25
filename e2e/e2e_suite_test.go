// Package e2e drives the real keepakonf binary as a subprocess — it is
// built once per run and every spec spawns sessions against it.
package e2e_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

// e2eVersion is stamped into the test binary so keepakonf.yaml's
// `version:` compares — unversioned builds ("dev") can never warn about
// a newer stamp.
const e2eVersion = "0.0.5"

//nolint:gochecknoglobals // gexec builds once in BeforeSuite; the path is shared suite state
var (
	binPath string

	_ = BeforeSuite(func() {
		path, err := gexec.Build("github.com/willoma/keepakonf/cmd/keepakonf",
			"-ldflags", "-X github.com/willoma/keepakonf/internal/version.Version="+e2eVersion)
		Expect(err).NotTo(HaveOccurred())

		binPath = path
	})

	_ = AfterSuite(func() {
		gexec.CleanupBuildArtifacts()
	})
)

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "e2e suite")
}
