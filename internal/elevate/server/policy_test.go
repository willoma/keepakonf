package server_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate/server"
)

var _ = Describe("Rendering the polkit policy", func() {
	It("names the action, caching default and binary", func() {
		xml := server.PolicyXML("/usr/bin/keepakonf")
		Expect(xml).To(And(
			ContainSubstring("io.github.willoma.keepakonf.helper"),
			ContainSubstring("auth_admin_keep"),
			ContainSubstring(`exec.path">/usr/bin/keepakonf<`),
		))
	})
})
