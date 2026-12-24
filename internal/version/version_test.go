package version_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/version"
)

var _ = DescribeTable("Newer",
	func(cfg, bin string, expected bool) {
		Expect(version.Newer(cfg, bin)).To(Equal(expected))
	},
	Entry("newer", "99.0.0", "0.0.5", true),
	Entry("same", "0.0.5", "0.0.5", false),
	Entry("older patch", "0.0.4", "0.0.5", false),
	Entry("newer minor", "0.1.0", "0.0.5", true),
	Entry("newer major", "1.0.0", "0.9.9", true),
	Entry("unparseable config version", "dev", "0.0.5", false),
	Entry("unparseable binary version", "0.0.9", "dev", false),
	Entry("v-prefixed is unparseable", "v1.2.3", "0.0.5", false),
	Entry("extra segments ignored", "1.2.3.4", "1.2.3", false),
	Entry("trims whitespace", " 1.2.4 \n", "1.2.3", true),
	Entry("two segments unparseable", "1.2", "1.2.3", false),
)
