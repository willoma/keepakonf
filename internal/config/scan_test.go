package config_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Scanning the config directory", func() {
	DescribeTable("when a top-level file is misplaced",
		func(name, expected string) {
			dir := confdir()
			write(dir, name, "[]\n")

			Expect(load(dir)).Error().To(beLoadError(filepath.Join(dir, name), expected))
		},
		Entry("rejects a .yml extension", "base.yml", "rename 'base.yml'"),
		Entry("rejects a non-YAML file", "notes.txt", "top level"),
	)

	Context("when a subdirectory holds payload files", func() {
		It("ignores the payload", func() {
			dir := confdir()
			write(dir, "base.yaml", "[]\n")

			payload := filepath.Join(dir, "files")
			Expect(os.Mkdir(payload, 0o755)).To(Succeed())
			write(payload, "payload.txt", "x\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(BeEmpty())
		})
	})
})
