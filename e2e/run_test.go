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
			session := runKeepakonfWithExitCode(1, withConfig(map[string]string{
				"keepakonf.yaml": "",
				"gtk.yaml":       fileGroup(".config/gtk-3.0/bookmarks", "hi"),
			}))

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("gtk:\n"),
				ContainSubstring(envValue(session, "HOME")+"/.config/gtk-3.0/bookmarks: missing"),
			)))
		})
	})

	Context("when every managed file conforms", func() {
		It("exits 0 and reports conformance", func() {
			Expect(
				runKeepakonfWithExitCode(0, func(root string) {
					writeConfig(root, map[string]string{
						"keepakonf.yaml": "",
						"a.yaml":         fileGroup(".x", "hi"),
					})
					seedHome(root, map[string]string{".x": "hi"})
				}),
			).To(HaveField("Out.Contents()", BeEquivalentTo("everything conforms\n")))
		})
	})

	Context("when a managed file's content differs", func() {
		It("exits 1 and reports the content drift", func() {
			Expect(
				runKeepakonfWithExitCode(1, func(root string) {
					writeConfig(root, map[string]string{
						"keepakonf.yaml": "",
						"a.yaml":         fileGroup(".x", "wanted"),
					})
					seedHome(root, map[string]string{".x": "actual"})
				}),
			).To(HaveField("Out.Contents()", ContainSubstring("content differs")))
		})
	})

	Context("when a managed path is a symlink", func() {
		It("exits 1 and reports the symlink drift", func() {
			Expect(
				runKeepakonfWithExitCode(1, func(root string) {
					writeConfig(root, map[string]string{
						"keepakonf.yaml": "",
						"a.yaml":         fileGroup(".x", "hi"),
					})
					Expect(os.Symlink("/etc/hostname", filepath.Join(root, ".x"))).To(Succeed())
				}),
			).To(HaveField("Out.Contents()", And(
				ContainSubstring("is a symlink"),
				ContainSubstring("-> /etc/hostname"),
			)))
		})
	})

	Context("when a directive errors", func() {
		It("reports the error without hiding another group's drift", func() {
			session := runKeepakonfWithExitCode(1, func(root string) {
				writeConfig(root, map[string]string{
					"keepakonf.yaml": "",
					"a.yaml":         fileGroup("blocker/child", "hi"),
					"b.yaml":         fileGroup(".y", "yo"),
				})
				// `blocker` is a regular file — stat of blocker/child fails ENOTDIR.
				seedHome(root, map[string]string{"blocker": "not a dir"})
			})

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("error:"),
				ContainSubstring("b:\n"),
				ContainSubstring(envValue(session, "HOME")+"/.y: missing"),
			)))
		})
	})

	Context("when the run is headless", func() {
		It("reports drift without prompting or mutating", func() {
			session := runKeepakonfWithExitCode(1, withConfig(map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "hi"),
			}))
			Expect(session.Err.Contents()).NotTo(ContainSubstring("Apply?"))
			Expect(filepath.Join(envValue(session, "HOME"), ".x")).NotTo(BeAnExistingFile())
		})
	})

	Context("when --no-apply is passed", func() {
		It("reports drift without mutating", func() {
			session := runKeepakonfWithExitCode(1, withConfig(map[string]string{
				"keepakonf.yaml": "",
				"a.yaml":         fileGroup(".x", "hi"),
			}), "-n")
			Expect(session).To(HaveField("Out.Contents()", ContainSubstring("missing")))
			Expect(filepath.Join(envValue(session, "HOME"), ".x")).NotTo(BeAnExistingFile())
		})
	})

	DescribeTable("when a run modifier from a later ticket is passed",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(map[string]string{"keepakonf.yaml": ""}), args...),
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
