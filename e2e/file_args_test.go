package e2e_test

import (
	"io/fs"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Managing file sources and modes", func() {
	It("applies a source payload from the config directory", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "",
			"files/gitconfig", "payload",
			"a.yaml", "- type: file\n  path: .x\n  source: files/gitconfig",
		), "-a")

		Expect(os.ReadFile(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal([]byte("payload\n")))
	})

	It("rejects a source escaping the config directory", func() {
		Expect(
			runKeepakonfWithExitCode(2, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", "- type: file\n  path: .x\n  source: ../outside",
			)),
		).To(HaveField("Err.Contents()", ContainSubstring("escapes")))
	})

	It("rejects content and source together", func() {
		Expect(
			runKeepakonfWithExitCode(2, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", "- type: file\n  path: .x\n  content: y\n  source: p",
			)),
		).To(HaveField("Err.Contents()", ContainSubstring("mutually exclusive")))
	})

	It("writes a declared mode", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "",
			"a.yaml", "- type: file\n  path: .x\n  content: hi\n  mode: \"600\"",
		), "-a")

		Expect(fileMode(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal(fs.FileMode(0o600)))
	})

	It("applies a default mode", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "defaults: {mode: \"600\"}",
			"a.yaml", "- type: file\n  path: .x\n  content: hi",
		), "-a")

		Expect(fileMode(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal(fs.FileMode(0o600)))
	})

	It("reports a differing mode as drift and apply fixes it", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", "- type: file\n  path: .x\n  content: \"hi\\n\"\n  mode: \"600\"",
		)
		seedHome(root, ".x", "hi")
		Expect(os.Chmod(filepath.Join(root, ".x"), 0o644)).To(Succeed())

		session := runKeepakonfIn(root, 1)
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("mode is 0644, expected 0600")))

		runKeepakonfIn(root, 0, "-a")
		Expect(fileMode(filepath.Join(root, ".x"))).To(Equal(fs.FileMode(0o600)))
	})
})
