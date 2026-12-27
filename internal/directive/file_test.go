package directive_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

// parseFile parses a `type: file` directive whose arguments are the YAML
// lines y.
//
//nolint:wrapcheck // test helper passes the parse error through to Gomega
func parseFile(y string) (*directive.Directive, error) {
	GinkgoHelper()

	parsed := &directive.Directive{}
	if err := yaml.Unmarshal([]byte("type: file\n"+y), parsed); err != nil {
		return nil, err
	}

	return parsed, nil
}

// mapResolver supplies default argument nodes by name.
type mapResolver map[string]*yaml.Node

func (resolver mapResolver) Arg(_ *yaml.Node, name string) *yaml.Node {
	return resolver[name]
}

// scalarNode builds a string scalar node.
func scalarNode(text string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
}

// parseFileWithResolver parses a `type: file` directive against resolver.
//
//nolint:wrapcheck // test helper passes the parse error through to Gomega
func parseFileWithResolver(y string, resolver directive.Resolver) (*directive.Directive, error) {
	GinkgoHelper()

	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte("type: file\n"+y), &doc)).To(Succeed())

	node := &doc
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		node = doc.Content[0]
	}

	return directive.Parse(node, resolver)
}

var _ = Describe("Parsing a file directive", func() {
	DescribeTable("when a required argument is missing",
		func(y, expected string) {
			Expect(parseFile(y)).Error().To(MatchError(ContainSubstring(expected)))
		},
		Entry("requires 'path' when content is present", "content: y\n", "'file' requires 'path'"),
		Entry("requires 'path' when no arguments are given", "", "'file' requires 'path'"),
		Entry("requires 'path' when path is null", "path: ~\ncontent: x\n", "'file' requires 'path'"),
		Entry("requires 'content' when path is present", "path: x\n", "'file' requires 'content'"),
		Entry("requires 'content' when content is null", "path: x\ncontent: ~\n", "'file' requires 'content'"),
	)

	DescribeTable("when path is not a scalar",
		func(y string) {
			Expect(parseFile(y)).Error().To(MatchError(ContainSubstring("'path' must be a string")))
		},
		Entry("rejects a list", "path: [x]\ncontent: x\n"),
		Entry("rejects a map", "path: {a: b}\ncontent: x\n"),
	)

	DescribeTable("when content is a scalar",
		func(y, expected string) {
			Expect(parseFile(y)).To(HaveField("Kind.Content", Equal([]byte(expected))))
		},
		Entry("keeps a string as-is", "path: x\ncontent: hi\n", "hi"),
		Entry("renders an integer in its string form", "path: x\ncontent: 42\n", "42"),
		Entry("renders a float in its string form", "path: x\ncontent: 1.5\n", "1.5"),
		Entry("renders a boolean in its string form", "path: x\ncontent: true\n", "true"),
	)

	DescribeTable("when content is not a scalar",
		func(y string) {
			Expect(parseFile(y)).Error().To(MatchError(ContainSubstring("'content' must be a scalar")))
		},
		Entry("rejects a list", "path: x\ncontent: [a, b]\n"),
		Entry("rejects a map", "path: x\ncontent: {k: v}\n"),
	)

	Describe("Resolving the path", func() {
		DescribeTable("when the path targets home",
			func(path, expected string) {
				Expect(parseFile("path: " + path + "\ncontent: x\n")).To(
					HaveField("Kind.Target", Equal(directive.HomeTarget{Rel: expected})),
				)
			},
			Entry("resolves a plain relative path under home", ".config/x", ".config/x"),
			Entry("resolves a ~/ path under home", "~/a/b", "a/b"),
			Entry("resolves .. components", "a/../b", "b"),
			Entry("resolves a number in its string form", "42", "42"),
		)

		DescribeTable("when the path is empty",
			func(path string) {
				Expect(parseFile("path: " + path + "\ncontent: x\n")).Error().To(
					MatchError(ContainSubstring("empty")),
				)
			},
			Entry("rejects an empty string", "''"),
			Entry("rejects '~'", "'~'"),
			Entry("rejects '.'", "'.'"),
		)

		DescribeTable("when the path escapes home",
			func(path string) {
				Expect(parseFile("path: " + path + "\ncontent: x\n")).Error().To(
					MatchError(ContainSubstring("escapes")),
				)
			},
			Entry("rejects a leading ..", "../x"),
			Entry("rejects a .. past the root", "a/../../b"),
			Entry("rejects a ~/ path escaping home", "~/../../etc/passwd"),
		)

		It("maps an absolute path to a system target", func() {
			Expect(parseFile("path: /etc/fstab\ncontent: x\n")).To(
				HaveField("Kind.Target", Equal(directive.SystemTarget{Path: "/etc/fstab"})),
			)
		})
	})

	DescribeTable("when an argument is unrecognized",
		func(key string) {
			Expect(parseFile("path: x\ncontent: y\n" + key + ": 1\n")).Error().To(
				MatchError(ContainSubstring("file: unrecognized argument '" + key + "'")),
			)
		},
		Entry("rejects 'format'", "format"),
		Entry("rejects 'ensure'", "ensure"),
		Entry("rejects 'fields'", "fields"),
		Entry("rejects 'lines'", "lines"),
		Entry("rejects 'block'", "block"),
		Entry("rejects 'source'", "source"),
		Entry("rejects 'mode'", "mode"),
		Entry("rejects 'user'", "user"),
		Entry("rejects 'group'", "group"),
		Entry("rejects 'bogus'", "bogus"),
		Entry("rejects 'depends'", "depends"),
		Entry("rejects 'defaults'", "defaults"),
	)

	Context("when arguments come from defaults", func() {
		It("fills a missing content from the resolver", func() {
			parsed, err := parseFileWithResolver("path: .x\n", mapResolver{
				"content": scalarNode("shared"),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Kind).To(HaveField("Content", Equal([]byte("shared"))))
		})

		It("keeps the directive's own key over the resolver", func() {
			parsed, err := parseFileWithResolver("path: .x\ncontent: own\n", mapResolver{
				"content": scalarNode("shared"),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Kind).To(HaveField("Content", Equal([]byte("own"))))
		})

		It("rejects a non-scalar default, naming the argument", func() {
			_, err := parseFileWithResolver("path: .x\n", mapResolver{
				"content": {Kind: yaml.MappingNode, Tag: "!!map"},
			})
			Expect(err).To(MatchError(ContainSubstring("'content' must be a scalar")))
		})
	})
})

var _ = Describe("Checking a file directive", func() {
	It("conforms when the live file matches the content", func() {
		home := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(home, ".x"), []byte("hi"), 0o644)).To(Succeed())

		parsed, err := parseFile("path: .x\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Check(directive.Env{Home: home})).To(Equal(directive.Conforms{}))
	})

	It("drifts when the live file differs, carrying both contents", func() {
		home := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(home, ".x"), []byte("actual"), 0o644)).To(Succeed())

		parsed, err := parseFile("path: .x\ncontent: wanted\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Check(directive.Env{Home: home})).To(And(
			BeAssignableToTypeOf(directive.Drifted{}),
			HaveField("Summary", Equal("content differs")),
			HaveField("Live", HaveValue(Equal("actual"))),
			HaveField("Expected", HaveValue(Equal("wanted"))),
		))
	})

	It("fails when a directory sits at the managed path", func() {
		home := GinkgoT().TempDir()
		Expect(os.Mkdir(filepath.Join(home, ".x"), 0o755)).To(Succeed())

		parsed, err := parseFile("path: .x\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Check(directive.Env{Home: home})).To(And(
			BeAssignableToTypeOf(directive.Failed{}),
			HaveField("Message", ContainSubstring("is a directory")),
		))
	})

	It("describes a home target as its absolute path", func() {
		home := GinkgoT().TempDir()
		parsed, err := parseFile("path: .config/x\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Describe(directive.Env{Home: home})).To(
			Equal(filepath.Join(home, ".config", "x")),
		)
	})

	It("describes a system target as itself", func() {
		parsed, err := parseFile("path: /etc/fstab\ncontent: hi\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed.Describe(directive.Env{})).To(Equal("/etc/fstab"))
	})
})
