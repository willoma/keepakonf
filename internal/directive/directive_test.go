package directive_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

// node parses a YAML document into its root node.
func node(y string) *yaml.Node {
	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte(y), &doc)).To(Succeed())
	Expect(doc.Content).NotTo(BeEmpty())

	return doc.Content[0]
}

var _ = Describe("Parse", func() {
	DescribeTable("envelope errors name group, index and problem",
		func(y, expected string) {
			_, err := directive.Parse("g", 2, node(y))
			Expect(err).To(MatchError(And(
				ContainSubstring("group 'g', directive #2:"),
				ContainSubstring(expected),
			)))
		},
		Entry("non-map directive", "- nope\n", "expected a map"),
		Entry("missing type", "path: x\ncontent: y\n", "missing required 'type'"),
		Entry("non-string type", "type: 5\n", "'type' must be a string"),
		Entry("non-string key", "type: file\n1: x\n", "non-string key"),
		Entry("reserved type package", "type: package\n", "type 'package' is not implemented in this version"),
		Entry("reserved type dconf", "type: dconf\n", "type 'dconf' is not implemented in this version"),
		Entry("unknown type", "type: bogus\n", "unknown directive type 'bogus'"),
	)

	It("keeps the type and collects the remaining args", func() {
		got, err := directive.Parse("g", 0, node("type: file\npath: x\ncontent: y\n"))
		Expect(err).NotTo(HaveOccurred())

		Expect(got.Type).To(Equal("file"))
		Expect(got.Args).To(HaveLen(2))
		Expect(got.Args).To(HaveKey("path"))
		Expect(got.Args).To(HaveKey("content"))
		Expect(got.When).To(BeNil())
	})

	It("collects when raw, out of the args", func() {
		got, err := directive.Parse("g", 0,
			node("type: file\npath: x\ncontent: y\nwhen: {hostname: h}\n"))
		Expect(err).NotTo(HaveOccurred())

		Expect(got.When).NotTo(BeNil())
		Expect(got.When.Kind).To(Equal(yaml.MappingNode))
		Expect(got.Args).NotTo(HaveKey("when"))
		Expect(got.Args).NotTo(HaveKey("type"))
	})
})
