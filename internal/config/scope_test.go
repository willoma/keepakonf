package config_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/directive"
)

// fileContent returns the content of a file directive.
func fileContent(item *directive.Directive) []byte {
	GinkgoHelper()

	file, ok := item.Kind.(*directive.File)
	Expect(ok).To(BeTrue(), "expected a file directive")

	return file.Content
}

var _ = Describe("Resolving default arguments", func() {
	It("cascades own keys, then group defaults, then global defaults", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "defaults: {content: global}\n")
		write(dir, "a.yaml", "content: group\ndirectives:\n"+
			"- type: file\n  path: .a\n"+
			"- type: file\n  path: .b\n  content: own\n")

		cfg, _ := loadOK(dir)

		Expect(cfg.Groups[0].Directives).To(HaveLen(2))
		Expect(fileContent(cfg.Groups[0].Directives[0])).To(Equal([]byte("group")))
		Expect(fileContent(cfg.Groups[0].Directives[1])).To(Equal([]byte("own")))
	})

	It("falls back to the global default when the group sets none", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "defaults: {content: shared}\n")
		write(dir, "a.yaml", "- type: file\n  path: .x\n")

		cfg, warnings := loadOK(dir)

		Expect(fileContent(cfg.Groups[0].Directives[0])).To(Equal([]byte("shared")))
		Expect(warnings).NotTo(ContainSubstring("never consumed"))
	})

	It("warns about an unconsumed group default, naming the site", func() {
		dir := confdir()
		write(dir, "a.yaml", "user: willow\ndirectives: []\n")

		_, warnings := loadOK(dir)

		Expect(warnings).To(And(
			ContainSubstring(filepath.Join(dir, "a.yaml")+" (group 'a')"),
			ContainSubstring("default 'user' was never consumed"),
		))
	})

	It("warns about an unconsumed global default, naming the site", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "defaults: {user: willow}\n")
		write(dir, "a.yaml", "[]\n")

		_, warnings := loadOK(dir)

		Expect(warnings).To(And(
			ContainSubstring(filepath.Join(dir, "keepakonf.yaml")),
			ContainSubstring("default 'user' was never consumed"),
		))
	})

	It("warns about a default the directive's own key shadows", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "defaults: {content: shared}\n")
		write(dir, "a.yaml", "- type: file\n  path: .x\n  content: own\n")

		_, warnings := loadOK(dir)

		Expect(warnings).To(ContainSubstring("default 'content' was never consumed"))
	})

	It("fails the consumer when a default has the wrong type", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "defaults: {content: {a: b}}\n")
		write(dir, "a.yaml", "- type: file\n  path: .x\n")

		Expect(load(dir)).Error().To(beLoadError(
			filepath.Join(dir, "a.yaml"),
			"group 'a'", "directive #0", "'content' must be a scalar",
		))
	})
})
