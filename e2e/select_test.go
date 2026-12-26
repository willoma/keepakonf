package e2e_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Scoping a run to groups", func() {
	Context("when -g names a group in another case", func() {
		It("runs only the matching group", func() {
			session := runKeepakonfWithExitCode(1, withConfig(
				"keepakonf.yaml", "",
				"gtk.yaml", fileGroup(".x", "hi"),
				"other.yaml", fileGroup(".y", "yo"),
			), "-g", "GTK")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("gtk:\n"),
				Not(ContainSubstring("other:\n")),
			)))
		})
	})

	Context("when -g is a glob", func() {
		It("runs only the matching groups", func() {
			session := runKeepakonfWithExitCode(1, withConfig(
				"keepakonf.yaml", "",
				"desktop.yaml", fileGroup(".x", "hi"),
				"base.yaml", fileGroup(".y", "yo"),
			), "-g", "desk*")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("desktop:\n"),
				Not(ContainSubstring("base:\n")),
			)))
		})
	})

	Context("when a selected group depends on others", func() {
		It("pulls the depends chain in dependency order", func() {
			session := runKeepakonfWithExitCode(1, withConfig(
				"keepakonf.yaml", "",
				"desk.yaml", "depends: mid\ndirectives:\n"+fileGroup(".desk", "d"),
				"mid.yaml", "depends: base\ndirectives:\n"+fileGroup(".mid", "m"),
				"base.yaml", fileGroup(".base", "b"),
				"other.yaml", fileGroup(".other", "o"),
			), "-g", "desk")

			out := session.Out.Contents()
			Expect(out).To(MatchRegexp(`(?s)base:\n.*mid:\n.*desk:\n`))
			Expect(out).NotTo(ContainSubstring("other:\n"))
		})
	})

	Context("when -g is repeated", func() {
		It("unions the matched groups", func() {
			session := runKeepakonfWithExitCode(1, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", fileGroup(".x", "hi"),
				"b.yaml", fileGroup(".y", "yo"),
				"c.yaml", fileGroup(".z", "zz"),
			), "-g", "a", "-g", "b")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("a:\n"),
				ContainSubstring("b:\n"),
				Not(ContainSubstring("c:\n")),
			)))
		})
	})

	Context("when -g is combined with --apply", func() {
		It("applies only the selected group", func() {
			root := GinkgoT().TempDir()
			writeConfig(root,
				"keepakonf.yaml", "",
				"a.yaml", fileGroup(".x", "hi"),
				"b.yaml", fileGroup(".y", "yo"),
			)

			session := runKeepakonfIn(root, 0, "-g", "a", "-a")
			Expect(session).To(HaveField("Out.Contents()", ContainSubstring("a: converged")))
			Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
			Expect(filepath.Join(root, ".y")).NotTo(BeAnExistingFile())
		})
	})

	DescribeTable("when a pattern matches no group",
		func(args ...string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"base.yaml", "[]",
				), args...),
			).To(HaveField("Err.Contents()", ContainSubstring("no group matches")))
		},
		Entry("rejects an unmatched name", "-g", "desktop"),
		Entry("rejects an unmatched glob", "--group", "desk*"),
	)

	Context("when a pattern is malformed", func() {
		It("exits 2, naming the invalid pattern", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"base.yaml", "[]",
				), "-g", "["),
			).To(HaveField("Err.Contents()", ContainSubstring("invalid group pattern '['")))
		})
	})
})
