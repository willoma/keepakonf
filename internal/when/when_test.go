package when_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/contextvars"
	"github.com/willoma/keepakonf/internal/when"
)

// parse parses a `when` value from its YAML text.
//
//nolint:wrapcheck // test helper passes the parse error through to Gomega
func parse(text string) (*when.Cond, error) {
	GinkgoHelper()

	var node yaml.Node

	Expect(yaml.Unmarshal([]byte(text), &node)).To(Succeed())

	value := &node
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		value = node.Content[0]
	}

	return when.Parse(value)
}

// match reports whether text matches ctx, failing on parse error.
func match(text string, ctx *contextvars.Context) bool {
	GinkgoHelper()

	cond, err := parse(text)
	Expect(err).NotTo(HaveOccurred())

	return cond.Matches(ctx)
}

// machineCtx is a fixed context for matching specs.
func machineCtx() contextvars.Context {
	return contextvars.Context{
		Hostname: "desk",
		Os:       "linux",
		Arch:     "amd64",
		Distrib:  "linuxmint",
		Family:   "ubuntu debian",
		Version:  "22",
		Codename: "jammy",
		Confdir:  "/home/u/.config/keepakonf",
	}
}

var _ = Describe("Parsing a when condition", func() {
	DescribeTable("when the shape is malformed",
		func(text, expected string) {
			Expect(parse(text)).Error().To(MatchError(ContainSubstring(expected)))
		},
		Entry("rejects a scalar", "hostname", "'when' must be a map or a list of maps"),
		Entry("rejects a number", "42", "'when' must be a map or a list of maps"),
		Entry("rejects null", "~", "'when' must be a map or a list of maps"),
		Entry("rejects a list of non-maps", "[[hostname]]", "'when' alternatives must be maps"),
		Entry("rejects a map value", "{distrib: {a: b}}",
			"'when' value for 'distrib' must be a string or a list of strings"),
		Entry("rejects a non-string list entry", "{distrib: [1]}",
			"'when' values for 'distrib' must be strings"),
		Entry("rejects a non-string key", "{1: x}", "'when' keys must be context var names"),
	)

	Context("when a var is unknown", func() {
		It("fails, naming it", func() {
			Expect(parse("{hostnam: x}")).Error().To(MatchError(
				ContainSubstring("unknown context var 'hostnam' in 'when'"),
			))
		})
	})
})

var _ = Describe("Matching a when condition", func() {
	DescribeTable("when matching against the machine context",
		func(text string, expected bool) {
			ctx := machineCtx()

			Expect(match(text, &ctx)).To(Equal(expected))
		},
		Entry("ANDs the keys of a map", "{hostname: desk, distrib: linuxmint}", true),
		Entry("fails when one key of a map misses", "{hostname: desk, distrib: arch}", false),
		Entry("ORs the maps of a list", "[{hostname: other}, {distrib: linuxmint}]", true),
		Entry("fails when no map of a list matches", "[{hostname: other}, {distrib: arch}]", false),
		Entry("matches any value of a list", "{distrib: [debian, linuxmint]}", true),
		Entry("fails when no value of a list matches", "{distrib: [debian, arch]}", false),
		Entry("ignores case on both sides", "{hostname: DESK}", true),
		Entry("matches a family token", "{family: debian}", true),
		Entry("matches another family token", "{family: ubuntu}", true),
		Entry("rejects a family that is not a token", "{family: arch}", false),
		Entry("rejects a partial family token", "{family: debia}", false),
		Entry("matches a family list entry", "{family: [arch, debian]}", true),
		Entry("matches every context var",
			"{os: linux, arch: amd64, version: '22', codename: jammy, "+
				"confdir: /home/u/.config/keepakonf}",
			true),
		Entry("matches an empty map", "{}", true),
		Entry("rejects an empty list", "[]", false),
	)

	Context("when a var is undetermined", func() {
		It("never matches, even against the empty string", func() {
			ctx := contextvars.Context{Hostname: "desk"}

			Expect(match("{distrib: arch}", &ctx)).To(BeFalse())
			Expect(match("{distrib: \"\"}", &ctx)).To(BeFalse())
			Expect(match("{family: arch}", &ctx)).To(BeFalse())
		})
	})
})

var _ = Describe("Listing the context vars", func() {
	It("matches the names contextvars reports", func() {
		Expect(when.Names()).To(Equal(contextvars.Names()))
	})
})
