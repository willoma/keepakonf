package version_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/version"
)

var _ = Describe("Deciding if the config is newer", func() {
	DescribeTable("when comparing the config version to the binary's",
		func(cfg, bin string, expected bool) {
			Expect(version.Newer(cfg, bin)).To(Equal(expected))
		},
		Entry("returns true for a newer config version", "99.0.0", "0.0.5", true),
		Entry("returns false for equal versions", "0.0.5", "0.0.5", false),
		Entry("returns false for an older patch", "0.0.4", "0.0.5", false),
		Entry("returns true for a newer minor", "0.1.0", "0.0.5", true),
		Entry("returns true for a newer major", "1.0.0", "0.9.9", true),
		Entry("returns false for an unparseable config version", "dev", "0.0.5", false),
		Entry("returns false for an unparseable binary version", "0.0.9", "dev", false),
		Entry("returns false for a v-prefixed version", "v1.2.3", "0.0.5", false),
		Entry("returns false for a version with extra segments", "1.2.3.4", "1.2.3", false),
		Entry("returns true for whitespace-padded versions", " 1.2.4 \n", "1.2.3", true),
		Entry("returns false for a two-segment version", "1.2", "1.2.3", false),
	)
})
