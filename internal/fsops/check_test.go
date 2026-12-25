package fsops_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/fsops"
)

var _ = Describe("Checking a target file", func() {
	It("conforms when the content matches byte for byte", func() {
		target := filepath.Join(GinkgoT().TempDir(), "f")
		Expect(os.WriteFile(target, []byte("hi\n"), 0o644)).To(Succeed())

		Expect(fsops.CheckTarget(target, []byte("hi\n"))).To(Equal(fsops.Result{Status: fsops.Conforms}))
	})

	It("drifts as missing when the target is absent, carrying the expected content", func() {
		target := filepath.Join(GinkgoT().TempDir(), "f")

		result := fsops.CheckTarget(target, []byte("hi\n"))
		Expect(result).To(And(
			HaveField("Status", Equal(fsops.Drifted)),
			HaveField("Summary", Equal("missing")),
			HaveField("Live", BeNil()),
			HaveField("Expected", HaveValue(Equal("hi\n"))),
		))
	})

	It("drifts when the content differs, carrying both contents", func() {
		target := filepath.Join(GinkgoT().TempDir(), "f")
		Expect(os.WriteFile(target, []byte("actual"), 0o644)).To(Succeed())

		result := fsops.CheckTarget(target, []byte("wanted"))
		Expect(result).To(And(
			HaveField("Status", Equal(fsops.Drifted)),
			HaveField("Summary", Equal("content differs")),
			HaveField("Live", HaveValue(Equal("actual"))),
			HaveField("Expected", HaveValue(Equal("wanted"))),
		))
	})

	It("drifts on a symlink, naming its destination", func() {
		target := filepath.Join(GinkgoT().TempDir(), "f")
		Expect(os.Symlink("/etc/hostname", target)).To(Succeed())

		result := fsops.CheckTarget(target, []byte("hi"))
		Expect(result).To(And(
			HaveField("Status", Equal(fsops.Drifted)),
			HaveField("Summary", Equal("is a symlink -> /etc/hostname")),
		))
	})

	It("fails on a directory at the target", func() {
		target := filepath.Join(GinkgoT().TempDir(), "f")
		Expect(os.Mkdir(target, 0o755)).To(Succeed())

		result := fsops.CheckTarget(target, []byte("hi"))
		Expect(result).To(And(
			HaveField("Status", Equal(fsops.Failed)),
			HaveField("Summary", And(ContainSubstring(target), ContainSubstring("is a directory"))),
		))
	})

	It("fails when the target can't be stat'ed", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "blocker"), []byte("not a dir"), 0o644)).To(Succeed())

		result := fsops.CheckTarget(filepath.Join(dir, "blocker", "child"), []byte("hi"))
		Expect(result).To(And(
			HaveField("Status", Equal(fsops.Failed)),
			HaveField("Summary", ContainSubstring("cannot stat")),
		))
	})

	It("fails when the target is unreadable", func() {
		if os.Geteuid() == 0 {
			Skip("permission checks don't hold as root")
		}

		target := filepath.Join(GinkgoT().TempDir(), "f")
		Expect(os.WriteFile(target, []byte("hi"), 0o000)).To(Succeed())

		result := fsops.CheckTarget(target, []byte("hi"))
		Expect(result).To(And(
			HaveField("Status", Equal(fsops.Failed)),
			HaveField("Summary", ContainSubstring("cannot read")),
		))
	})
})
