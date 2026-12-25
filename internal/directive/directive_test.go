package directive_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

// node parses a YAML document into its root node.
func node(y string) *yaml.Node {
	GinkgoHelper()

	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte(y), &doc)).To(Succeed())
	Expect(doc.Content).NotTo(BeEmpty())

	return doc.Content[0]
}

var _ = Describe("Parse", func() {
	DescribeTable("envelope errors name group, index and problem",
		func(y, expected string) {
			Expect(directive.Parse("g", 2, node(y))).Error().To(MatchError(And(
				ContainSubstring("group 'g', directive #2:"),
				ContainSubstring(expected),
			)))
		},
		Entry("when the directive is not a map", "- nope\n", "expected a map"),
		Entry("when type is missing", "path: x\ncontent: y\n", "missing required 'type'"),
		Entry("when type is not a string", "type: 5\n", "'type' must be a string"),
		Entry("when a key is not a string", "type: file\n1: x\n", "non-string key"),
		Entry("when the type is reserved 'package'", "type: package\n", "type 'package' is not implemented in this version"),
		Entry("when the type is reserved 'dconf'", "type: dconf\n", "type 'dconf' is not implemented in this version"),
		Entry("when the type is unknown", "type: bogus\n", "unknown directive type 'bogus'"),
	)

	It("keeps the type and collects the remaining args", func() {
		Expect(
			directive.Parse("g", 0, node("type: file\npath: x\ncontent: y\n")),
		).To(And(
			HaveField("Type", Equal("file")),
			HaveField("When", BeNil()),
			HaveField("Args", And(HaveLen(2), HaveKey("path"), HaveKey("content"))),
		))
	})

	It("collects when raw, out of the args", func() {
		Expect(
			directive.Parse("g", 0,
				node("type: file\npath: x\ncontent: y\nwhen: {hostname: h}\n")),
		).To(And(
			HaveField("When", Not(BeNil())),
			HaveField("When.Kind", Equal(yaml.MappingNode)),
			HaveField("Args", And(Not(HaveKey("when")), Not(HaveKey("type")))),
		))
	})
})
