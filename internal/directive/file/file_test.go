package file_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive/file"
)

// parse parses a YAML mapping of file arguments.
//
//nolint:wrapcheck // test helper passes the parse error through to Gomega
func parse(y string) (*file.File, error) {
	GinkgoHelper()

	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte(y), &doc)).To(Succeed())
	Expect(doc.Content).NotTo(BeEmpty())

	root := doc.Content[0]
	Expect(root.Kind).To(Equal(yaml.MappingNode))

	args := make(map[string]*yaml.Node, len(root.Content)/2)
	for i := 0; i < len(root.Content); i += 2 {
		args[root.Content[i].Value] = root.Content[i+1]
	}

	parsed, err := file.Parse(args)

	return parsed, err
}

var _ = Describe("Parsing a file directive", func() {
	DescribeTable("when a required argument is missing",
		func(y, expected string) {
			Expect(parse(y)).Error().To(MatchError(ContainSubstring(expected)))
		},
		Entry("requires 'path' when content is present", "content: y\n", "'file' requires 'path'"),
		Entry("requires 'path' when no arguments are given", "{}\n", "'file' requires 'path'"),
		Entry("requires 'content' when path is present", "path: x\n", "'file' requires 'content'"),
	)

	DescribeTable("when path is not a string",
		func(y string) {
			Expect(parse(y)).Error().To(MatchError(ContainSubstring("'path' must be a string")))
		},
		Entry("rejects a number", "path: 42\ncontent: x\n"),
		Entry("rejects a list", "path: [x]\ncontent: x\n"),
		Entry("rejects null", "path:\ncontent: x\n"),
	)

	DescribeTable("when content is a scalar",
		func(y, expected string) {
			Expect(parse(y)).To(HaveField("Content", Equal([]byte(expected))))
		},
		Entry("keeps a string as-is", "path: x\ncontent: hi\n", "hi"),
		Entry("renders an integer in its string form", "path: x\ncontent: 42\n", "42"),
		Entry("renders a float in its string form", "path: x\ncontent: 1.5\n", "1.5"),
		Entry("renders a boolean in its string form", "path: x\ncontent: true\n", "true"),
	)

	DescribeTable("when content is not a scalar",
		func(y string) {
			Expect(parse(y)).Error().To(MatchError(ContainSubstring("'content' must be a scalar")))
		},
		Entry("rejects a list", "path: x\ncontent: [a, b]\n"),
		Entry("rejects a map", "path: x\ncontent: {k: v}\n"),
		Entry("rejects null", "path: x\ncontent: ~\n"),
	)

	Describe("Resolving the path", func() {
		DescribeTable("when the path targets home",
			func(path, expected string) {
				Expect(parse("path: " + path + "\ncontent: x\n")).To(
					HaveField("Target", Equal(file.HomeTarget{Rel: expected})),
				)
			},
			Entry("resolves a plain relative path under home", ".config/x", ".config/x"),
			Entry("resolves a ~/ path under home", "~/a/b", "a/b"),
			Entry("resolves .. components", "a/../b", "b"),
		)

		DescribeTable("when the path is empty",
			func(path string) {
				Expect(parse("path: " + path + "\ncontent: x\n")).Error().To(
					MatchError(ContainSubstring("empty")),
				)
			},
			Entry("rejects an empty string", "''"),
			Entry("rejects '~'", "'~'"),
			Entry("rejects '.'", "'.'"),
		)

		DescribeTable("when the path escapes home",
			func(path string) {
				Expect(parse("path: " + path + "\ncontent: x\n")).Error().To(
					MatchError(ContainSubstring("escapes")),
				)
			},
			Entry("rejects a leading ..", "../x"),
			Entry("rejects a .. past the root", "a/../../b"),
			Entry("rejects a ~/ path escaping home", "~/../../etc/passwd"),
		)

		It("maps an absolute path to a system target", func() {
			Expect(parse("path: /etc/fstab\ncontent: x\n")).To(
				HaveField("Target", Equal(file.SystemTarget{Path: "/etc/fstab"})),
			)
		})

		It("rejects a named-user path as not implemented", func() {
			Expect(parse("path: ~root/x\ncontent: x\n")).Error().To(
				MatchError(ContainSubstring("not implemented")),
			)
		})

		It("treats a bare ~user as an empty path", func() {
			Expect(parse("path: ~root\ncontent: x\n")).Error().To(
				MatchError(ContainSubstring("empty")),
			)
		})
	})

	DescribeTable("when an argument is not implemented in this version",
		func(key string) {
			Expect(parse("path: x\ncontent: y\n" + key + ": whatever\n")).Error().To(
				MatchError(And(
					ContainSubstring("'"+key+"'"),
					ContainSubstring("not implemented"),
				)),
			)
		},
		Entry("rejects reserved 'format'", "format"),
		Entry("rejects reserved 'ensure'", "ensure"),
		Entry("rejects reserved 'fields'", "fields"),
		Entry("rejects reserved 'lines'", "lines"),
		Entry("rejects reserved 'block'", "block"),
		Entry("rejects 'source'", "source"),
		Entry("rejects 'mode'", "mode"),
		Entry("rejects 'user'", "user"),
		Entry("rejects 'group'", "group"),
	)

	DescribeTable("when an argument is unrecognized",
		func(key string) {
			Expect(parse("path: x\ncontent: y\n" + key + ": 1\n")).Error().To(
				MatchError(ContainSubstring("unrecognized argument '" + key + "' for type 'file'")),
			)
		},
		Entry("rejects 'bogus'", "bogus"),
		Entry("rejects 'depends'", "depends"),
		Entry("rejects 'defaults'", "defaults"),
	)
})
