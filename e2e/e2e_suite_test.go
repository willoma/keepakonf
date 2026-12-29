// Package e2e drives the real keepakonf binary as a subprocess — it is
// built once per run and every spec spawns sessions against it.
package e2e_test

import (
	"os"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

//nolint:gochecknoglobals // gexec builds once in BeforeSuite; the path is shared suite state
var binPath string

// e2eVersion is stamped into the test binary so keepakonf.yaml's
// `version:` compares — unversioned builds ("dev") can never warn about
// a newer stamp.
const e2eVersion = "0.0.5"

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "e2e suite")
}

var _ = BeforeSuite(func() {
	var err error

	// The binary under test is pure Go: os/user parses /etc/passwd and
	// /etc/group directly instead of calling libc/NSS. The test binary
	// itself keeps cgo for -race.
	env := make([]string, 0, len(os.Environ())+1)
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "CGO_ENABLED=") {
			env = append(env, entry)
		}
	}

	env = append(env, "CGO_ENABLED=0")

	binPath, err = gexec.BuildWithEnvironment(
		"github.com/willoma/keepakonf/cmd/keepakonf",
		env,
		"-ldflags", "-X github.com/willoma/keepakonf/internal/version.Version="+e2eVersion,
	)

	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	gexec.CleanupBuildArtifacts()
})
