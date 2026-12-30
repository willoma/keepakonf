package e2e_test

import (
	"io/fs"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/elevate"
)

var _ = Describe("Serving the system helper protocol", func() {
	It("checks, applies and re-checks a full copy", func() {
		target := filepath.Join(GinkgoT().TempDir(), "etc", "motd")
		operation := fullCopy(target, "hello system", new(fs.FileMode(0o644)))
		helper := startHelper()

		helper.send(elevate.Message{Kind: elevate.CheckKind, ID: 1, Op: &operation})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.VerdictKind)),
			HaveField("ID", Equal(uint64(1))),
			HaveField("Verdict.Status", Equal(elevate.VerdictDrifted)),
			HaveField("Verdict.Summary", Equal("missing")),
		))

		helper.send(elevate.Message{Kind: elevate.ApplyKind, ID: 2, Op: &operation})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedKind)),
			HaveField("ID", Equal(uint64(2))),
			HaveField("Error", BeEmpty()),
		))
		Expect(os.ReadFile(target)).To(Equal([]byte("hello system")))

		helper.send(elevate.Message{Kind: elevate.CheckKind, ID: 3, Op: &operation})
		Expect(helper.receive()).To(HaveField("Verdict.Status", Equal(elevate.VerdictConforms)))

		modeDrift := operation
		modeDrift.Mode = new(fs.FileMode(0o600))
		helper.send(elevate.Message{Kind: elevate.CheckKind, ID: 4, Op: &modeDrift})
		Expect(helper.receive()).To(And(
			HaveField("Verdict.Status", Equal(elevate.VerdictDrifted)),
			HaveField("Verdict.Summary", ContainSubstring("mode")),
		))

		Expect(helper.finish()).To(BeZero())
	})

	It("chowns an owned apply's file and created parents", func() {
		dir := GinkgoT().TempDir()
		target := filepath.Join(dir, "sub", "owned")
		uid, gid := uint32(os.Geteuid()), uint32(os.Getegid())
		operation := fullCopy(target, "x", nil)
		operation.Owner = &elevate.Owner{UID: &uid, GID: &gid}
		helper := startHelper()

		helper.send(elevate.Message{Kind: elevate.ApplyKind, ID: 1, Op: &operation})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedKind)),
			HaveField("Error", BeEmpty()),
		))

		for _, path := range []string{filepath.Join(dir, "sub"), target} {
			ownerUID, ownerGID := ownerIDs(path)
			Expect(ownerUID).To(Equal(uid), path)
			Expect(ownerGID).To(Equal(gid), path)
		}

		Expect(helper.finish()).To(BeZero())
	})

	It("reports an apply failure as a reply and keeps serving", func() {
		blocked := filepath.Join(GinkgoT().TempDir(), "blocked")
		Expect(os.Mkdir(blocked, 0o755)).To(Succeed())

		helper := startHelper()

		helper.send(elevate.Message{
			Kind: elevate.ApplyKind,
			ID:   1,
			Op:   new(fullCopy(blocked, "x", nil)),
		})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedKind)),
			HaveField("Error", ContainSubstring("cannot write")),
		))

		helper.send(elevate.Message{
			Kind: elevate.CheckKind,
			ID:   2,
			Op:   new(fullCopy(filepath.Join(GinkgoT().TempDir(), "free"), "x", nil)),
		})
		Expect(helper.receive()).To(HaveField("Kind", Equal(elevate.VerdictKind)))

		Expect(helper.finish()).To(BeZero())
	})

	It("reports a bad request as a reply and keeps serving", func() {
		helper := startHelper()

		helper.send(elevate.Message{Kind: "bogus", ID: 5})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.BadRequestKind)),
			HaveField("ID", Equal(uint64(5))),
			HaveField("Error", Not(BeEmpty())),
		))

		helper.send(elevate.Message{
			Kind: elevate.CheckKind,
			ID:   6,
			Op:   new(fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"), "x", nil)),
		})
		Expect(helper.receive()).To(HaveField("Kind", Equal(elevate.VerdictKind)))

		Expect(helper.finish()).To(BeZero())
	})

	It("exits 2 on a malformed stream", func() {
		helper := startHelper()

		helper.sendRaw([]byte("{not gob"))
		Expect(helper.finish()).To(Equal(2))
	})

	It("installs the policy under the sysroot on request", func() {
		sysroot := GinkgoT().TempDir()
		GinkgoT().Setenv("KEEPAKONF_SYSROOT", sysroot)

		helper := startHelper()

		helper.send(elevate.Message{Kind: elevate.InstallPolicyKind, ID: 1})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedKind)),
			HaveField("Error", BeEmpty()),
		))

		policy := filepath.Join(sysroot, "usr", "share", "polkit-1", "actions",
			"io.github.willoma.keepakonf.helper.policy")
		Expect(policy).To(BeAnExistingFile())
		Expect(os.ReadFile(policy)).To(ContainSubstring("io.github.willoma.keepakonf.helper"))

		Expect(helper.finish()).To(BeZero())
	})

	It("reports an install-policy failure as a reply and keeps serving", func() {
		sysroot := filepath.Join(GinkgoT().TempDir(), "not-a-dir")
		Expect(os.WriteFile(sysroot, nil, 0o644)).To(Succeed())
		GinkgoT().Setenv("KEEPAKONF_SYSROOT", sysroot)

		helper := startHelper()

		helper.send(elevate.Message{Kind: elevate.InstallPolicyKind, ID: 1})
		Expect(helper.receive()).To(And(
			HaveField("Kind", Equal(elevate.AppliedKind)),
			HaveField("Error", ContainSubstring("cannot create")),
		))

		helper.send(elevate.Message{
			Kind: elevate.CheckKind,
			ID:   2,
			Op:   new(fullCopy(filepath.Join(GinkgoT().TempDir(), "missing"), "x", nil)),
		})
		Expect(helper.receive()).To(HaveField("Kind", Equal(elevate.VerdictKind)))

		Expect(helper.finish()).To(BeZero())
	})
})
