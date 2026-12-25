package e2e_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Running the check engine", func() {
	Context("when a managed file is missing", func() {
		It("exits 1 and reports it grouped under its group name", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"gtk.yaml":       fileGroup(".config/gtk-3.0/bookmarks", "hi"),
			})

			Expect(runKeepakonfIn(1, xdg)).To(HaveField("Out.Contents()", And(
				ContainSubstring("gtk:\n"),
				ContainSubstring(xdg+"/.config/gtk-3.0/bookmarks: missing"),
			)))
		})
	})

	Context("when every managed file conforms", func() {
		It("exits 0 and reports conformance", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "hi"),
			})
			Expect(os.WriteFile(filepath.Join(xdg, ".x"), []byte("hi"), 0o644)).To(Succeed())

			Expect(runKeepakonfIn(0, xdg)).To(HaveField("Out.Contents()", BeEquivalentTo("everything conforms\n")))
		})
	})

	Context("when a managed file's content differs", func() {
		It("exits 1 and reports the content drift", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "wanted"),
			})
			Expect(os.WriteFile(filepath.Join(xdg, ".x"), []byte("actual"), 0o644)).To(Succeed())

			Expect(runKeepakonfIn(1, xdg)).To(HaveField("Out.Contents()", ContainSubstring("content differs")))
		})
	})

	Context("when a managed path is a symlink", func() {
		It("exits 1 and reports the symlink drift", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "hi"),
			})
			Expect(os.Symlink("/etc/hostname", filepath.Join(xdg, ".x"))).To(Succeed())

			Expect(runKeepakonfIn(1, xdg)).To(HaveField("Out.Contents()", And(
				ContainSubstring("is a symlink"),
				ContainSubstring("-> /etc/hostname"),
			)))
		})
	})

	Context("when a directive errors", func() {
		It("reports the error without hiding another group's drift", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup("blocker/child", "hi"),
				"b.yaml":         fileGroup(".y", "yo"),
			})
			// `blocker` is a regular file — stat of blocker/child fails ENOTDIR.
			Expect(os.WriteFile(filepath.Join(xdg, "blocker"), []byte("not a dir"), 0o644)).To(Succeed())

			Expect(runKeepakonfIn(1, xdg)).To(HaveField("Out.Contents()", And(
				ContainSubstring("error:"),
				ContainSubstring("b:\n"),
				ContainSubstring(filepath.Join(xdg, ".y")+": missing"),
			)))
		})
	})

	Context("when the run is headless", func() {
		It("reports drift without prompting or mutating", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "hi"),
			})

			session := runKeepakonfIn(1, xdg)
			Expect(session.Err.Contents()).NotTo(ContainSubstring("Apply?"))
			Expect(filepath.Join(xdg, ".x")).NotTo(BeAnExistingFile())
		})
	})

	Context("when --no-apply is passed", func() {
		It("reports drift without mutating", func() {
			xdg := GinkgoT().TempDir()
			writeConfig(xdg, map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "hi"),
			})

			Expect(runKeepakonfIn(1, xdg, "-n")).To(HaveField("Out.Contents()", ContainSubstring("missing")))
			Expect(filepath.Join(xdg, ".x")).NotTo(BeAnExistingFile())
		})
	})

	DescribeTable("when a run modifier from a later ticket is passed",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, map[string]string{"keepakonf.yaml": ""}, args...),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("not implemented"),
				ContainSubstring(args[0]),
			)))
		},
		Entry("rejects --apply", "--apply"),
		Entry("rejects --group", "--group", "desktop"),
		Entry("rejects --verbose", "--verbose"),
		Entry("rejects --quiet", "--quiet"),
	)
})
