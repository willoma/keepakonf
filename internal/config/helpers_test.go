package config_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
	"github.com/willoma/keepakonf/internal/runctx"
)

// confdir builds a temp config dir with an empty keepakonf.yaml.
func confdir() string {
	GinkgoHelper()

	dir := filepath.Join(GinkgoT().TempDir(), "keepakonf")
	Expect(os.MkdirAll(dir, 0o755)).To(Succeed())
	write(dir, "keepakonf.yaml", "")

	return dir
}

func write(dir, name, content string) {
	GinkgoHelper()

	Expect(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)).To(Succeed())
}

// load runs LoadFrom, collecting warnings for assertions.
func load(dir string) (*config.Config, string, error) {
	var warn bytes.Buffer

	cfg, err := config.LoadFrom(runctx.NewFrom(context.Background(), "", dir, "missing", "also-missing"), &warn)

	return cfg, warn.String(), err
}

// loadOK runs LoadFrom expecting success — the spec only sees what it
// asserts on.
func loadOK(dir string) (cfg *config.Config, warnings string) {
	GinkgoHelper()

	cfg, warnings, err := load(dir)
	Expect(err).NotTo(HaveOccurred())

	return cfg, warnings
}

// beLoadError matches a load failure by type and location — a *config.Error
// carrying path ("" when the failure is not file-scoped) — plus the
// message fragments naming the specific problem.
//
//nolint:ireturn // a matcher factory returns a matcher
func beLoadError(path string, wants ...string) OmegaMatcher {
	matchers := make([]OmegaMatcher, 0, 2+len(wants))
	matchers = append(matchers,
		BeAssignableToTypeOf(&config.Error{}),
		HaveField("Path", Equal(path)),
	)

	for _, want := range wants {
		matchers = append(matchers, MatchError(ContainSubstring(want)))
	}

	return And(matchers...)
}
