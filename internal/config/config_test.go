package config_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/config"
)

// confdir builds a temp config dir with an empty keepakonf.yaml.
func confdir() string {
	dir := filepath.Join(GinkgoT().TempDir(), "keepakonf")
	Expect(os.MkdirAll(dir, 0o755)).To(Succeed())
	write(dir, "keepakonf.yaml", "")

	return dir
}

func write(dir, name, content string) {
	Expect(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)).To(Succeed())
}

// load runs LoadFrom, collecting warnings for assertions.
func load(dir string) (*config.Config, string, error) {
	var warn bytes.Buffer

	cfg, err := config.LoadFrom(dir, &warn)

	return cfg, warn.String(), err
}

var _ = Describe("LoadFrom", func() {
	It("errors when the directory is missing", func() {
		missing := filepath.Join(GinkgoT().TempDir(), "keepakonf")

		_, _, err := load(missing)
		Expect(err).To(MatchError(ContainSubstring("config directory not found")))
		Expect(err.Error()).To(ContainSubstring("expected a directory holding keepakonf.yaml"))
	})

	It("errors when keepakonf.yaml is missing", func() {
		dir := filepath.Join(GinkgoT().TempDir(), "keepakonf")
		Expect(os.MkdirAll(dir, 0o755)).To(Succeed())

		_, _, err := load(dir)
		Expect(err).To(MatchError(ContainSubstring("missing required tool settings file keepakonf.yaml")))
	})

	It("loads an empty config directory", func() {
		cfg, warnings, err := load(confdir())
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.Groups).To(BeEmpty())
		Expect(warnings).To(BeEmpty())
	})

	DescribeTable("keepakonf.yaml shape errors",
		func(content, expected string) {
			dir := confdir()
			write(dir, "keepakonf.yaml", content)

			_, _, err := load(dir)
			Expect(err).To(MatchError(ContainSubstring(expected)))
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

			_, _, err := load(dir)
			Expect(err).To(MatchError(ContainSubstring("'" + name + "' cannot be set as a default")))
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

		_, warnings, err := load(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(warnings).To(ContainSubstring("unknown key 'future_key'"))
	})

	It("warns about a non-string remote but loads", func() {
		dir := confdir()
		write(dir, "keepakonf.yaml", "remote: 5\n")

		_, warnings, err := load(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(warnings).To(ContainSubstring("'remote' should be a string"))
	})

	It("accepts string and null remote silently", func() {
		for _, remote := range []string{"remote: git@host:x\n", "remote:\n"} {
			dir := confdir()
			write(dir, "keepakonf.yaml", remote)

			_, warnings, err := load(dir)
			Expect(err).NotTo(HaveOccurred())
			Expect(warnings).NotTo(ContainSubstring("remote"))
		}
	})

	DescribeTable("top-level file rules",
		func(name, expected string) {
			dir := confdir()
			write(dir, name, "[]\n")

			_, _, err := load(dir)
			Expect(err).To(MatchError(ContainSubstring(expected)))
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

		_, _, err := load(dir)
		Expect(err).NotTo(HaveOccurred())
	})

	DescribeTable("group file shape errors",
		func(content, expected string) {
			dir := confdir()
			write(dir, "a.yaml", content)

			_, _, err := load(dir)
			Expect(err).To(MatchError(ContainSubstring(expected)))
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

		cfg, _, err := load(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.Groups).To(HaveLen(1))

		g := cfg.Groups[0]
		Expect(g.Name).To(Equal("a"))
		Expect(g.Directives).To(HaveLen(1))
		Expect(g.Directives[0].Type).To(Equal("file"))
	})

	It("collects description, depends, when and defaults", func() {
		dir := confdir()
		write(dir, "b.yaml", "depends: a\n")
		write(dir, "a.yaml",
			"description: Desktop\nwhen: {hostname: h}\nuser: willow\ndirectives: []\n")

		cfg, _, err := load(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(cfg.Groups).To(HaveLen(2))

		a := cfg.Groups[0] // a runs first — b depends on it
		Expect(a.Name).To(Equal("a"))
		Expect(a.Description).To(Equal("Desktop"))
		Expect(a.When).NotTo(BeNil())
		Expect(a.Directives).To(BeEmpty())

		Expect(cfg.Groups[1].Name).To(Equal("b"))
		Expect(cfg.Groups[1].Depends).To(Equal([]string{"a"}))
	})

	DescribeTable("depends accepts the YAML shapes",
		func(content string, expected []string) {
			dir := confdir()
			write(dir, "base.yaml", "[]\n")
			write(dir, "a.yaml", content)

			cfg, _, err := load(dir)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Groups).To(HaveLen(2))

			for _, g := range cfg.Groups {
				if g.Name == "a" {
					Expect(g.Depends).To(Equal(expected))
				}
			}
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

		cfg, _, err := load(dir)
		Expect(err).NotTo(HaveOccurred())

		names := make([]string, 0, len(cfg.Groups))
		for _, g := range cfg.Groups {
			names = append(names, g.Name)
		}

		Expect(names).To(Equal([]string{"base", "aaa", "desk"}))
	})

	It("rejects an unknown dependency, naming the group", func() {
		dir := confdir()
		write(dir, "a.yaml", "depends: nope\ndirectives: []\n")

		_, _, err := load(dir)
		Expect(err).To(MatchError(ContainSubstring("group 'a': unknown dependency 'nope'")))
	})

	It("rejects a dependency cycle, naming the groups", func() {
		dir := confdir()
		write(dir, "a.yaml", "depends: b\n")
		write(dir, "b.yaml", "depends: a\n")

		_, _, err := load(dir)
		Expect(err).To(MatchError(ContainSubstring("dependency cycle involving group(s): a, b")))
	})

	It("rejects a self-dependency as a cycle", func() {
		dir := confdir()
		write(dir, "a.yaml", "depends: a\n")

		_, _, err := load(dir)
		Expect(err).To(MatchError(ContainSubstring("cycle")))
	})

	It("names path, group and index in directive errors", func() {
		dir := confdir()
		write(dir, "base.yaml", "- type: file\n  path: .x\n- type: bogus\n")

		_, _, err := load(dir)
		Expect(err).To(MatchError(And(
			ContainSubstring("base.yaml"),
			ContainSubstring("group 'base'"),
			ContainSubstring("directive #1"),
			ContainSubstring("unknown directive type 'bogus'"),
		)))
	})

	It("carries the file path in the typed error", func() {
		dir := confdir()
		write(dir, "a.yaml", "directives: nope\n")

		_, _, err := load(dir)

		var cfgErr *config.Error

		Expect(errors.As(err, &cfgErr)).To(BeTrue())
		Expect(cfgErr.Path).To(Equal(filepath.Join(dir, "a.yaml")))
	})
})
