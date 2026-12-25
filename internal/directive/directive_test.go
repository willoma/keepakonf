package directive_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

var (
	_ = Describe("Parsing a directive", func() {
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
			Entry("names group and index for unknown 'package'",
				"type: package\n", "unknown directive type 'package'"),
			Entry("names group and index for unknown 'dconf'",
				"type: dconf\n", "unknown directive type 'dconf'"),
			Entry("names group and index for an unknown type", "type: bogus\n", "unknown directive type 'bogus'"),
		)

		Context("when the envelope is valid", func() {
			It("parses the type and the file payload", func() {
				Expect(
					directive.Parse("g", 0, node("type: file\npath: .x\ncontent: hi\n")),
				).To(And(
					HaveField("Type", Equal("file")),
					HaveField("When", BeNil()),
					HaveField("Kind", And(
						BeAssignableToTypeOf(&directive.File{}),
						HaveField("Target", Equal(directive.HomeTarget{Rel: ".x"})),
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
					HaveField("Kind", BeAssignableToTypeOf(&directive.File{})),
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

		Context("when invoking check or apply", func() {
			It("delegates check to the file kind", func() {
				home := GinkgoT().TempDir()
				parsed, err := parseFile("path: x\ncontent: y\n")
				Expect(err).NotTo(HaveOccurred())
				Expect(parsed.Check(directive.Env{Home: home})).To(And(
					BeAssignableToTypeOf(directive.Drifted{}),
					HaveField("Summary", Equal("missing")),
				))
			})

			It("delegates describe to the file kind", func() {
				parsed, err := parseFile("path: x\ncontent: y\n")
				Expect(err).NotTo(HaveOccurred())
				Expect(parsed.Describe(directive.Env{Home: "/home/willow"})).To(Equal("/home/willow/x"))
			})

			It("delegates apply to the file kind", func() {
				parsed, err := parseFile("path: x\ncontent: y\n")
				Expect(err).NotTo(HaveOccurred())
				Expect(parsed.Apply(directive.Env{Home: "/home/willow"})).To(Succeed())
			})
		})
	})

	_ = Describe("Rendering a verdict", func() {
		DescribeTable("when converted to text",
			func(verdict directive.Verdict, expected string) {
				Expect(verdict.String()).To(Equal(expected))
			},
			Entry("renders Conforms", directive.Conforms{}, "conforms"),
			Entry("renders Drifted as its summary", directive.Drifted{Summary: "missing"}, "missing"),
			Entry("renders Failed with an error prefix", directive.Failed{Message: "boom"}, "error: boom"),
			Entry("renders Skipped", directive.Skipped{}, "skipped"),
		)
	})

	_ = Describe("Checking verdict conformance", func() {
		DescribeTable("when asking whether a verdict conforms",
			func(verdict directive.Verdict, expected bool) {
				Expect(verdict.Conforming()).To(Equal(expected))
			},
			Entry("counts Conforms", directive.Conforms{}, true),
			Entry("counts Skipped", directive.Skipped{}, true),
			Entry("rejects Drifted", directive.Drifted{Summary: "missing"}, false),
			Entry("rejects Failed", directive.Failed{Message: "boom"}, false),
		)
	})
)

// node parses a YAML document into its root node.
func node(y string) *yaml.Node {
	GinkgoHelper()

	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte(y), &doc)).To(Succeed())
	Expect(doc.Content).NotTo(BeEmpty())

	return doc.Content[0]
}
