package e2e_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// Mirrors rust/tests/context.rs.
var _ = Describe("context", func() {
	It("dumps the determined vars without a config dir", func() {
		session := keepakonfIn(GinkgoT().TempDir(), "context")
		Expect(session.ExitCode()).To(Equal(0))

		for _, field := range []string{"hostname:", "os:", "arch:", "confdir:"} {
			Expect(session.Out.Contents()).To(ContainSubstring(field), "missing "+field)
		}

		Expect(session.Out.Contents()).NotTo(MatchRegexp(`(?m)^\w+:\s*$`),
			"undetermined vars are hidden, not printed empty")
	})

	It("reflects XDG_CONFIG_HOME", func() {
		xdg := GinkgoT().TempDir()
		session := keepakonfIn(xdg, "context")

		Expect(session.Out.Contents()).To(ContainSubstring("confdir: " + filepath.Join(xdg, "keepakonf")))
	})
})
