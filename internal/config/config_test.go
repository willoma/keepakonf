package config_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
)

var _ = Describe("Loading a config directory", func() {
	Context("when the config directory cannot be located", func() {
		It("returns ErrNoConfigDir", func() {
			Expect(load("")).Error().To(MatchError(config.ErrNoConfigDir))
		})
	})

	Context("when the config directory does not exist", func() {
		It("fails, explaining what the directory should hold", func() {
			missing := filepath.Join(GinkgoT().TempDir(), "keepakonf")

			Expect(load(missing)).Error().To(beLoadError("",
				"config directory not found",
				"expected a directory holding keepakonf.yaml"))
		})
	})

	Context("when keepakonf.yaml is missing", func() {
		It("fails, naming the missing file", func() {
			dir := filepath.Join(GinkgoT().TempDir(), "keepakonf")
			Expect(os.MkdirAll(dir, 0o755)).To(Succeed())

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"),
				"missing required tool settings file keepakonf.yaml",
			))
		})
	})

	Context("when the config directory is empty", func() {
		It("loads an empty config", func() {
			// The trailing return asserts no warnings were emitted.
			Expect(
				loadOK(confdir()),
			).To(HaveField("Groups", BeEmpty()))
		})
	})
})
