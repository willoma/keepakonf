package e2e_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Adjusting report verbosity", func() {
	Context("when -v is passed", func() {
		It("shows conforming directives and a unified diff", func() {
			session := runKeepakonfWithExitCode(1, func(root string) {
				writeConfig(root,
					"keepakonf.yaml", "",
					"a.yaml", fileGroup(".ok", `"same\n"`)+"\n"+fileGroup(".y", `"new\n"`),
				)
				seedHome(root, ".ok", "same", ".y", "old")
			}, "-v")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring(".ok: conforms"),
				ContainSubstring("--- live"),
				ContainSubstring("+++ expected"),
				ContainSubstring("-old"),
				ContainSubstring("+new"),
			)))
		})

		It("diffs a missing file as all additions", func() {
			session := runKeepakonfWithExitCode(1, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", fileGroup(".x", `"line1\nline2\n"`),
			), "-v")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("+++ expected"),
				ContainSubstring("+line1"),
				ContainSubstring("+line2"),
			)))
		})

		It("lists conforming directives when everything conforms", func() {
			session := runKeepakonfWithExitCode(0, func(root string) {
				writeConfig(root,
					"keepakonf.yaml", "",
					"a.yaml", fileGroup(".x", `"hi\n"`),
				)
				seedHome(root, ".x", "hi")
			}, "-v")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("a:\n"),
				ContainSubstring(".x: conforms"),
				Not(ContainSubstring("everything conforms")),
			)))
		})
	})

	Context("when -v is not passed", func() {
		It("hides conforming directives and diffs", func() {
			session := runKeepakonfWithExitCode(1, func(root string) {
				writeConfig(root,
					"keepakonf.yaml", "",
					"a.yaml", fileGroup(".ok", `"same\n"`)+"\n"+fileGroup(".y", `"new\n"`),
				)
				seedHome(root, ".ok", "same", ".y", "old")
			})

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("content differs"),
				Not(ContainSubstring("conforms")),
				Not(ContainSubstring("--- live")),
				Not(ContainSubstring("-old")),
			)))
		})
	})

	Context("when -q is passed", func() {
		It("prints nothing on drift-only runs", func() {
			session := runKeepakonfWithExitCode(1, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", fileGroup(".y", "yo"),
			), "-q")

			Expect(session).To(HaveField("Out.Contents()", BeEmpty()))
		})

		It("prints errors only", func() {
			session := runKeepakonfWithExitCode(1, func(root string) {
				writeConfig(root,
					"keepakonf.yaml", "",
					"a.yaml", fileGroup(".dir", "x")+"\n"+fileGroup(".y", "yo"),
				)
				Expect(os.Mkdir(filepath.Join(root, ".dir"), 0o755)).To(Succeed())
			}, "-q")

			Expect(session).To(HaveField("Out.Contents()", And(
				ContainSubstring("error:"),
				Not(ContainSubstring("missing")),
			)))
		})

		It("prints nothing when everything conforms", func() {
			session := runKeepakonfWithExitCode(0, func(root string) {
				writeConfig(root,
					"keepakonf.yaml", "",
					"a.yaml", fileGroup(".x", `"hi\n"`),
				)
				seedHome(root, ".x", "hi")
			}, "-q")

			Expect(session).To(HaveField("Out.Contents()", BeEmpty()))
		})
	})
})
