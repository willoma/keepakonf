package config_test

import (
	"bytes"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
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

	cfg, err := config.LoadFrom(dir, &warn)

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

var _ = Describe("LoadFrom", func() {
	It("errors when the directory is missing", func() {
		missing := filepath.Join(GinkgoT().TempDir(), "keepakonf")

		Expect(load(missing)).Error().To(beLoadError("",
			"config directory not found",
			"expected a directory holding keepakonf.yaml"))
	})

	It("errors when keepakonf.yaml is missing", func() {
		dir := filepath.Join(GinkgoT().TempDir(), "keepakonf")
		Expect(os.MkdirAll(dir, 0o755)).To(Succeed())

		Expect(load(dir)).Error().To(beLoadError(
			filepath.Join(dir, "keepakonf.yaml"),
			"missing required tool settings file keepakonf.yaml",
		))
	})

	It("loads an empty config directory", func() {
		// The trailing return asserts no warnings were emitted.
		Expect(
			loadOK(confdir()),
		).To(HaveField("Groups", BeEmpty()))
	})

	DescribeTable("keepakonf.yaml shape errors",
		func(content, expected string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"), expected,
			))
		},
		Entry("a list instead of a map", "- x\n", "expected a YAML map of tool settings"),
		Entry("a non-string key", "1: x\n", "non-string key in keepakonf.yaml"),
		Entry("invalid YAML", "a: [unclosed\n", "invalid YAML"),
		Entry("multiple documents", "a: 1\n---\nb: 2\n", "invalid YAML"),
		Entry("non-map defaults", "defaults: nope\n", "'defaults:' must be a map"),
		Entry("non-string defaults key", "defaults: {1: x}\n", "non-string key in 'defaults:'"),
	)

	DescribeTable("reserved names cannot be defaults",
		func(name string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", "defaults: {"+name+": x}\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"),
				"'"+name+"' cannot be set as a default",
			))
		},
		Entry("type", "type"),
		Entry("when", "when"),
		Entry("depends", "depends"),
		Entry("description", "description"),
		Entry("directives", "directives"),
		Entry("defaults", "defaults"),
	)

	It("warns about unknown keepakonf.yaml keys but loads", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "future_key: 1\n")

		_, warnings := loadOK(dir)
		Expect(warnings).To(ContainSubstring("unknown key 'future_key'"))
	})

	It("warns about a non-string remote but loads", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "remote: 5\n")

		_, warnings := loadOK(dir)
		Expect(warnings).To(ContainSubstring("'remote' should be a string"))
	})

	DescribeTable("accepts string and null remote silently",
		func(remote string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", remote)

			_, warnings := loadOK(dir)
			Expect(warnings).NotTo(ContainSubstring("remote"))
		},
		Entry("a string", "remote: git@host:x\n"),
		Entry("null", "remote:\n"),
	)

	DescribeTable("top-level file rules",
		func(name, expected string) {
			dir := confdir()
			write(dir, name, "[]\n")

			Expect(load(dir)).Error().To(beLoadError(filepath.Join(dir, name), expected))
		},
		Entry(".yml extension", "base.yml", "rename 'base.yml'"),
		Entry("non-YAML file", "notes.txt", "top level"),
	)

	It("ignores subdirectories — they are payload space", func() {
		dir := confdir()
		write(dir, "base.yaml", "[]\n")

		payload := filepath.Join(dir, "files")
		Expect(os.Mkdir(payload, 0o755)).To(Succeed())
		write(payload, "payload.txt", "x\n")

		_, warnings := loadOK(dir)
		Expect(warnings).To(BeEmpty())
	})

	DescribeTable("group file shape errors",
		func(content, expected string) {
			dir := confdir()
			write(dir, "a.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(filepath.Join(dir, "a.yaml"), expected))
		},
		Entry("empty file", "", "expected a list of directives or a map"),
		Entry("a scalar", "nope\n", "expected a list of directives or a map"),
		Entry("a non-string key", "1: x\n", "non-string key in group file"),
		Entry("non-string description", "description: 5\n", "'description' must be a string"),
		Entry("non-list directives", "directives: nope\n", "'directives' must be a list"),
		Entry("non-string depends entry", "depends: [5]\n", "'depends' entries must be group names (strings)"),
		Entry("invalid YAML", "- [unclosed\n", "invalid YAML"),
		Entry("reserved default name", "type: file\n", "cannot be set as a default"),
	)

	It("parses a bare directive list", func() {
		dir := confdir()
		write(dir, "a.yaml", "- type: file\n  path: .x\n  content: hi\n")

		Expect(
			loadOK(dir),
		).To(HaveField("Groups", HaveExactElements(
			And(
				HaveField("Name", Equal("a")),
				HaveField("Directives", ContainElement(HaveField("Type", Equal("file")))),
			),
		)))
	})

	It("collects description, depends, when and defaults", func() {
		dir := confdir()
		write(dir, "b.yaml", "depends: a\n")
		write(dir, "a.yaml",
			"description: Desktop\nwhen: {hostname: h}\nuser: willow\ndirectives: []\n")

		// a runs first — b depends on it
		Expect(
			loadOK(dir),
		).To(HaveField("Groups", HaveExactElements(
			And(
				HaveField("Name", Equal("a")),
				HaveField("Description", Equal("Desktop")),
				HaveField("When", Not(BeNil())),
				HaveField("Directives", BeEmpty()),
			),
			And(
				HaveField("Name", Equal("b")),
				HaveField("Depends", Equal([]string{"a"})),
			),
		)))
	})

	DescribeTable("depends accepts the YAML shapes",
		func(content string, expected []string) {
			dir := confdir()
			write(dir, "base.yaml", "[]\n")
			write(dir, "a.yaml", content)

			Expect(
				loadOK(dir),
			).To(HaveField("Groups", And(
				HaveLen(2),
				ContainElement(And(
					HaveField("Name", Equal("a")),
					HaveField("Depends", Equal(expected)),
				)),
			)))
		},
		Entry("a single string", "depends: base\n", []string{"base"}),
		Entry("a list", "depends: [base]\n", []string{"base"}),
		Entry("null", "depends:\n", nil),
		Entry("absent", "[]\n", nil),
	)

	It("orders groups by depends with an alphabetical tiebreak", func() {
		dir := confdir()
		write(dir, "desk.yaml", "depends: base\ndirectives: []\n")
		write(dir, "aaa.yaml", "depends: base\ndirectives: []\n")
		write(dir, "base.yaml", "[]\n")

		Expect(
			loadOK(dir),
		).To(HaveField("Groups", HaveExactElements(
			HaveField("Name", Equal("base")),
			HaveField("Name", Equal("aaa")),
			HaveField("Name", Equal("desk")),
		)))
	})

	It("rejects an unknown dependency, naming the group", func() {
		dir := confdir()
		write(dir, "a.yaml", "depends: nope\ndirectives: []\n")

		Expect(load(dir)).Error().To(beLoadError(
			"", "group 'a': unknown dependency 'nope'",
		))
	})

	It("rejects a dependency cycle, naming the groups", func() {
		dir := confdir()
		write(dir, "a.yaml", "depends: b\n")
		write(dir, "b.yaml", "depends: a\n")

		Expect(load(dir)).Error().To(beLoadError(
			"", "dependency cycle involving group(s): a, b",
		))
	})

	It("rejects a self-dependency as a cycle", func() {
		dir := confdir()
		write(dir, "a.yaml", "depends: a\n")

		Expect(load(dir)).Error().To(beLoadError("", "cycle"))
	})

	It("names path, group and index in directive errors", func() {
		dir := confdir()
		write(dir, "base.yaml", "- type: file\n  path: .x\n- type: bogus\n")

		Expect(load(dir)).Error().To(beLoadError(
			filepath.Join(dir, "base.yaml"),
			"group 'base'", "directive #1", "unknown directive type 'bogus'",
		))
	})

	It("carries the file path in the typed error", func() {
		dir := confdir()
		write(dir, "a.yaml", "directives: nope\n")

		Expect(load(dir)).Error().To(beLoadError(
			filepath.Join(dir, "a.yaml"), "'directives' must be a list",
		))
	})
})
