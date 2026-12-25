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
	Entry("when the config version is newer", "99.0.0", "0.0.5", true),
	Entry("when the versions are equal", "0.0.5", "0.0.5", false),
	Entry("when the config version is an older patch", "0.0.4", "0.0.5", false),
	Entry("when the config version is a newer minor", "0.1.0", "0.0.5", true),
	Entry("when the config version is a newer major", "1.0.0", "0.9.9", true),
	Entry("when the config version is unparseable", "dev", "0.0.5", false),
	Entry("when the binary version is unparseable", "0.0.9", "dev", false),
	Entry("when a version is v-prefixed", "v1.2.3", "0.0.5", false),
	Entry("when a version has extra segments", "1.2.3.4", "1.2.3", false),
	Entry("when versions carry whitespace", " 1.2.4 \n", "1.2.3", true),
	Entry("when a version has two segments", "1.2", "1.2.3", false),
)
