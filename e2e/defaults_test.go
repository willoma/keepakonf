package e2e_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Resolving default arguments", func() {
	It("fills a missing directive argument from the global default", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "defaults: {content: shared}",
			"a.yaml", "- type: file\n  path: .x",
		), "-a")

		Expect(os.ReadFile(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal([]byte("shared")))
	})

	It("prefers group defaults over global defaults and own keys over both", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "defaults: {content: global}",
			"a.yaml", "content: group\ndirectives:\n"+
				"- type: file\n  path: .x\n"+
				"- type: file\n  path: .y\n  content: own",
		), "-a")

		home := envValue(session, "HOME")
		Expect(os.ReadFile(filepath.Join(home, ".x"))).To(Equal([]byte("group")))
		Expect(os.ReadFile(filepath.Join(home, ".y"))).To(Equal([]byte("own")))
	})

	It("fails the consumer when a default has the wrong type", func() {
		Expect(
			runKeepakonfWithExitCode(2, withConfig(
				"keepakonf.yaml", "defaults: {content: {a: b}}",
				"a.yaml", "- type: file\n  path: .x",
			)),
		).To(HaveField("Err.Contents()", And(
			ContainSubstring("'content' must be a scalar"),
			ContainSubstring("directive #0"),
		)))
	})

	It("does not warn about consumed defaults", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "defaults: {content: shared}",
			"a.yaml", "- type: file\n  path: .x",
		), "-a")

		Expect(session.Err.Contents()).NotTo(ContainSubstring("never consumed"))
	})

	It("warns about an unconsumed group default but loads", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "",
			"a.yaml", "user: willow\ndirectives: []",
		))

		Expect(session).To(HaveField("Err.Contents()", And(
			ContainSubstring("'user'"),
			ContainSubstring("never consumed"),
		)))
	})

	It("warns about an unconsumed keepakonf.yaml default but loads", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "defaults: {user: willow}",
			"a.yaml", "[]",
		))

		Expect(session).To(HaveField("Err.Contents()", And(
			ContainSubstring("'user'"),
			ContainSubstring("never consumed"),
		)))
	})
})
