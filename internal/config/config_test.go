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

var _ = Describe("Loading a config directory", func() {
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

	DescribeTable("when keepakonf.yaml is malformed",
		func(content, expected string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"), expected,
			))
		},
		Entry("rejects a list instead of a map", "- x\n", "expected a YAML map of tool settings"),
		Entry("rejects a non-string key", "1: x\n", "non-string key in keepakonf.yaml"),
		Entry("rejects invalid YAML", "a: [unclosed\n", "invalid YAML"),
		Entry("rejects multiple documents", "a: 1\n---\nb: 2\n", "invalid YAML"),
		Entry("rejects non-map defaults", "defaults: nope\n", "'defaults:' must be a map"),
		Entry("rejects a non-string defaults key", "defaults: {1: x}\n", "non-string key in 'defaults:'"),
	)

	DescribeTable("when a reserved name is given as a default",
		func(name string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", "defaults: {"+name+": x}\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "keepakonf.yaml"),
				"'"+name+"' cannot be set as a default",
			))
		},
		Entry("rejects 'type'", "type"),
		Entry("rejects 'when'", "when"),
		Entry("rejects 'depends'", "depends"),
		Entry("rejects 'description'", "description"),
		Entry("rejects 'directives'", "directives"),
		Entry("rejects 'defaults'", "defaults"),
	)

	Context("when keepakonf.yaml has an unknown key", func() {
		It("warns but loads", func() {
			dir := confdir()
			write(dir, "keepakonf.yaml", "future_key: 1\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("unknown key 'future_key'"))
		})
	})

	Context("when remote is not a string", func() {
		It("warns but loads", func() {
			dir := confdir()
			write(dir, "keepakonf.yaml", "remote: 5\n")

			_, warnings := loadOK(dir)
			Expect(warnings).To(ContainSubstring("'remote' should be a string"))
		})
	})

	DescribeTable("for the remote key",
		func(remote string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", remote)

			_, warnings := loadOK(dir)
			Expect(warnings).NotTo(ContainSubstring("remote"))
		},
		Entry("accepts a string without warning", "remote: git@host:x\n"),
		Entry("accepts null without warning", "remote:\n"),
	)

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

	DescribeTable("when a group file is malformed",
		func(content, expected string) {
			dir := confdir()
			write(dir, "a.yaml", content)

			Expect(load(dir)).Error().To(beLoadError(filepath.Join(dir, "a.yaml"), expected))
		},
		Entry("rejects an empty file", "", "expected a list of directives or a map"),
		Entry("rejects a scalar", "nope\n", "expected a list of directives or a map"),
		Entry("rejects a non-string key", "1: x\n", "non-string key in group file"),
		Entry("rejects a non-string description", "description: 5\n", "'description' must be a string"),
		Entry("rejects non-list directives", "directives: nope\n", "'directives' must be a list"),
		Entry("rejects a non-string depends entry", "depends: [5]\n", "'depends' entries must be group names (strings)"),
		Entry("rejects invalid YAML", "- [unclosed\n", "invalid YAML"),
		Entry("rejects a reserved default name", "type: file\n", "cannot be set as a default"),
	)

	Context("when a group file is a bare directive list", func() {
		It("parses the group", func() {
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
	})

	Context("when a group file maps group settings", func() {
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
	})

	DescribeTable("for the depends key",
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
		Entry("accepts a single string", "depends: base\n", []string{"base"}),
		Entry("accepts a list", "depends: [base]\n", []string{"base"}),
		Entry("accepts null", "depends:\n", nil),
		Entry("accepts its absence", "[]\n", nil),
	)

	Context("when groups depend on each other", func() {
		It("orders them by depends with an alphabetical tiebreak", func() {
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
	})

	Context("when a depends entry names an unknown group", func() {
		It("fails, naming the group", func() {
			dir := confdir()
			write(dir, "a.yaml", "depends: nope\ndirectives: []\n")

			Expect(load(dir)).Error().To(beLoadError(
				"", "group 'a': unknown dependency 'nope'",
			))
		})
	})

	Context("when groups depend cyclically", func() {
		It("fails, naming the cycle", func() {
			dir := confdir()
			write(dir, "a.yaml", "depends: b\n")
			write(dir, "b.yaml", "depends: a\n")

			Expect(load(dir)).Error().To(beLoadError(
				"", "dependency cycle involving group(s): a, b",
			))
		})
	})

	Context("when a group depends on itself", func() {
		It("fails as a cycle", func() {
			dir := confdir()
			write(dir, "a.yaml", "depends: a\n")

			Expect(load(dir)).Error().To(beLoadError("", "cycle"))
		})
	})

	Context("when a directive is malformed", func() {
		It("names the path, group and index in the error", func() {
			dir := confdir()
			write(dir, "base.yaml", "- type: file\n  path: .x\n  content: hi\n- type: bogus\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "base.yaml"),
				"group 'base'", "directive #1", "unknown directive type 'bogus'",
			))
		})
	})

	Context("when a group file fails to parse", func() {
		It("names the file in the typed error", func() {
			dir := confdir()
			write(dir, "a.yaml", "directives: nope\n")

			Expect(load(dir)).Error().To(beLoadError(
				filepath.Join(dir, "a.yaml"), "'directives' must be a list",
			))
		})
	})
})
