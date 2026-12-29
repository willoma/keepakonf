package client_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
	"github.com/willoma/keepakonf/internal/elevate/client"
)

// fullCopy builds a full-copy op writing "x" at path.
func fullCopy(path string) elevate.SysOp {
	return elevate.SysOp{
		Kind:    elevate.FullCopy,
		Path:    path,
		Content: []byte("x"),
	}
}

var _ = Describe("Preflighting system operations", func() {
	It("never needs elevation without ops", func() {
		Expect(client.NeedFor(nil, false)).To(Equal(client.NeedNone))
		Expect(client.NeedFor(nil, true)).To(Equal(client.NeedNone))
	})

	Context("when the target is missing", func() {
		It("needs elevation only when the run applies", func() {
			ops := []elevate.SysOp{fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"))}

			Expect(client.NeedFor(ops, false)).To(Equal(client.NeedNone))
			Expect(client.NeedFor(ops, true)).To(Equal(client.NeedApply))
		})
	})

	Context("when the target is readable", func() {
		It("needs elevation only when the run applies", func() {
			path := filepath.Join(GinkgoT().TempDir(), "readable")
			Expect(os.WriteFile(path, []byte("x"), 0o644)).To(Succeed())

			ops := []elevate.SysOp{fullCopy(path)}

			Expect(client.NeedFor(ops, false)).To(Equal(client.NeedNone))
			Expect(client.NeedFor(ops, true)).To(Equal(client.NeedApply))
		})
	})

	Context("when the target's read is restricted", func() {
		BeforeEach(func() {
			if os.Geteuid() == 0 {
				Skip("permission checks don't hold as root")
			}
		})

		It("needs a check even without apply", func() {
			path := filepath.Join(GinkgoT().TempDir(), "locked")
			Expect(os.WriteFile(path, []byte("x"), 0o600)).To(Succeed())
			Expect(os.Chmod(path, 0o000)).To(Succeed())

			ops := []elevate.SysOp{fullCopy(path)}

			Expect(client.NeedFor(ops, false)).To(Equal(client.NeedCheck))
			Expect(client.NeedFor(ops, true)).To(Equal(client.NeedCheck))
		})
	})

	It("describes the op by its path", func() {
		Expect(fullCopy("/etc/motd").Describe()).To(Equal("/etc/motd"))
	})
})
