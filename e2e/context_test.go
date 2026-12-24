package e2e_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
)

// Mirrors rust/tests/context.rs.
var _ = Describe("context", func() {
	It("dumps the determined vars without a config dir", func() {
		Expect(keepakonfIn(GinkgoT().TempDir(), "context")).To(And(
			gexec.Exit(0),
			HaveField("Out.Contents()", And(
				ContainSubstring("hostname:"),
				ContainSubstring("os:"),
				ContainSubstring("arch:"),
				ContainSubstring("confdir:"),
				Not(MatchRegexp(`(?m)^\w+:\s*$`)), // undetermined vars are hidden, not printed empty
			)),
		))
	})

	It("reflects XDG_CONFIG_HOME", func() {
		xdg := GinkgoT().TempDir()

		Expect(keepakonfIn(xdg, "context")).To(HaveField("Out.Contents()",
			ContainSubstring("confdir: "+filepath.Join(xdg, "keepakonf"))))
	})
})
