package directive_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/runctx"
)

// testContext builds a run context targeting home with an idle System.
func testContext(home string) *runctx.Context {
	return runctx.NewFrom(context.Background(), home, "", "missing", "also-missing")
}

// parseDirective parses a directive from its YAML document.
func parseDirective(y string) (*directive.Directive, error) {
	GinkgoHelper()

	parsed, _, err := parseDirectiveWarnings(y)

	return parsed, err
}

// parseDirectiveWarnings parses a directive against a bare run context,
// surfacing the parse warnings.
//
//nolint:wrapcheck // test helper passes the parse error through to Gomega
func parseDirectiveWarnings(y string) (*directive.Directive, []string, error) {
	GinkgoHelper()

	var doc yaml.Node

	Expect(yaml.Unmarshal([]byte(y), &doc)).To(Succeed())

	node := &doc
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		node = doc.Content[0]
	}

	ctx := runctx.NewFrom(context.Background(), "", "", "missing", "also-missing")

	return directive.Parse(ctx, node, nil)
}

var _ = Describe("Parsing a directive", func() {
	DescribeTable("when a directive envelope is malformed",
		func(y, expected string) {
			Expect(parseDirective(y)).Error().To(MatchError(ContainSubstring(expected)))
		},
		Entry("rejects a non-map directive", "- nope\n", "expected a map"),
		Entry("rejects a missing type", "path: x\ncontent: y\n", "missing required 'type'"),
		Entry("rejects a non-scalar type", "type: [a]\n", "cannot construct"),
		Entry("reads a number type in its string form", "type: 5\n", "unknown directive type '5'"),
		Entry("reads a non-string key as an argument name", "type: file\n1: x\n", "unrecognized argument '1'"),
		Entry("rejects unknown 'package'", "type: package\n", "unknown directive type 'package'"),
		Entry("rejects unknown 'dconf'", "type: dconf\n", "unknown directive type 'dconf'"),
		Entry("rejects an unknown type", "type: bogus\n", "unknown directive type 'bogus'"),
		Entry("rejects a scalar 'when'",
			"type: file\npath: x\ncontent: y\nwhen: hostname\n",
			"'when' must be a map or a list of maps"),
		Entry("rejects a non-string 'when' value",
			"type: file\npath: x\ncontent: y\nwhen: {hostname: [1]}\n",
			"'when' values for 'hostname' must be strings"),
	)

	Context("when the condition names an unknown var", func() {
		It("warns and keeps the condition", func() {
			parsed, warnings, err := parseDirectiveWarnings(
				"type: file\npath: x\ncontent: y\nwhen: {hostnam: x}\n",
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(warnings).To(ConsistOf("unknown context var 'hostnam' in 'when'"))
			Expect(parsed.When).NotTo(BeNil())
		})
	})

	Context("when the envelope is valid", func() {
		It("parses the type and the file payload", func() {
			Expect(
				parseDirective("type: file\npath: .x\ncontent: hi\n"),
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

		It("parses the `when` condition out of the file args", func() {
			Expect(
				parseDirective("type: file\npath: x\ncontent: y\nwhen: {hostname: h}\n"),
			).To(And(
				HaveField("When", Not(BeNil())),
				HaveField("Kind", BeAssignableToTypeOf(&directive.File{})),
			))
		})
	})

	Context("when a file directive is malformed", func() {
		It("names the missing argument", func() {
			Expect(parseDirective("type: file\npath: x\n")).Error().To(
				MatchError(ContainSubstring("'file' requires 'content'")),
			)
		})
	})

	Context("when invoking check or apply", func() {
		It("delegates check to the file kind", func() {
			home := GinkgoT().TempDir()
			parsed, err := parseFile("path: x\ncontent: y\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Check(testContext(home))).To(And(
				BeAssignableToTypeOf(directive.Drifted{}),
				HaveField("Summary", Equal("missing")),
			))
		})

		It("delegates describe to the file kind", func() {
			home := GinkgoT().TempDir()
			parsed, err := parseFile("path: x\ncontent: y\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Describe(testContext(home))).To(Equal(filepath.Join(home, "x")))
		})

		It("delegates apply to the file kind", func() {
			home := GinkgoT().TempDir()
			parsed, err := parseFile("path: x\ncontent: y\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Apply(testContext(home))).To(Succeed())
			Expect(os.ReadFile(filepath.Join(home, "x"))).To(Equal([]byte("y")))
		})
	})
})

var _ = Describe("Rendering a verdict", func() {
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

var _ = Describe("Checking verdict conformance", func() {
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
