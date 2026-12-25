package directive_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/directive/file"
)

// node parses a YAML document into its root node.
func node(y string) *yaml.Node {
	GinkgoHelper()

	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte(y), &doc)).To(Succeed())
	Expect(doc.Content).NotTo(BeEmpty())

	return doc.Content[0]
}

var _ = Describe("Parsing a directive", func() {
	DescribeTable("when a directive envelope is malformed",
		func(y, expected string) {
			Expect(directive.Parse("g", 2, node(y))).Error().To(MatchError(And(
				ContainSubstring("group 'g', directive #2:"),
				ContainSubstring(expected),
			)))
		},
		Entry("names group and index for a non-map directive", "- nope\n", "expected a map"),
		Entry("names group and index for a missing type", "path: x\ncontent: y\n", "missing required 'type'"),
		Entry("names group and index for a non-string type", "type: 5\n", "'type' must be a string"),
		Entry("names group and index for a non-string key", "type: file\n1: x\n", "non-string key"),
		Entry("names group and index for reserved 'package'",
			"type: package\n", "type 'package' is not implemented in this version"),
		Entry("names group and index for reserved 'dconf'",
			"type: dconf\n", "type 'dconf' is not implemented in this version"),
		Entry("names group and index for an unknown type", "type: bogus\n", "unknown directive type 'bogus'"),
	)

	Context("when the envelope is valid", func() {
		It("parses the type and the file payload", func() {
			Expect(
				directive.Parse("g", 0, node("type: file\npath: .x\ncontent: hi\n")),
			).To(And(
				HaveField("Type", Equal("file")),
				HaveField("When", BeNil()),
				HaveField("File", And(
					Not(BeNil()),
					HaveField("Target", Equal(file.HomeTarget{Rel: ".x"})),
					HaveField("Content", Equal([]byte("hi"))),
				)),
			))
		})

		It("keeps the `when` node raw and out of the file args", func() {
			Expect(
				directive.Parse("g", 0,
					node("type: file\npath: x\ncontent: y\nwhen: {hostname: h}\n")),
			).To(And(
				HaveField("When", Not(BeNil())),
				HaveField("When.Kind", Equal(yaml.MappingNode)),
				HaveField("File", Not(BeNil())),
			))
		})
	})

	Context("when a file directive is malformed", func() {
		It("names the group and index for a missing argument", func() {
			Expect(directive.Parse("g", 2, node("type: file\npath: x\n"))).Error().To(MatchError(And(
				ContainSubstring("group 'g', directive #2:"),
				ContainSubstring("'file' requires 'content'"),
			)))
		})
	})
})
