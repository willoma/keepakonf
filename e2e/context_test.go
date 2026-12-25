package e2e_test

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("context", func() {
	It("dumps the determined vars without a config dir", func() {
		Expect(
			runKeepakonfWithExitCode(0, nil, "context"),
		).To(HaveField("Out.Contents()", And(
			ContainSubstring("hostname:"),
			ContainSubstring("os:"),
			ContainSubstring("arch:"),
			ContainSubstring("confdir:"),
			Not(MatchRegexp(`(?m)^\w+:\s*$`)), // undetermined vars are hidden, not printed empty
		)))
	})

	It("reflects XDG_CONFIG_HOME", func() {
		session := runKeepakonfWithExitCode(0, nil, "context")
		xdg := envValue(session, "XDG_CONFIG_HOME")

		Expect(session.Out.Contents()).To(
			ContainSubstring("confdir: " + filepath.Join(xdg, "keepakonf")),
		)
	})
})
