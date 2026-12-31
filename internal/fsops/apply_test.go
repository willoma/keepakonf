package fsops_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/fsops"
)

var _ = Describe("Applying a target file", func() {
	It("writes the content, creating missing parent directories", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "d", "e", "f")

		Expect(fsops.ApplyTarget(target, []byte("hi"), nil, nil)).To(Succeed())
		Expect(os.ReadFile(target)).To(Equal([]byte("hi")))
		Expect(filepath.Join(root, "d")).To(BeADirectory())
		Expect(filepath.Join(root, "d", "e")).To(BeADirectory())
		Expect(filepath.Glob(filepath.Join(root, "d", "e", ".f.keepakonf-*"))).To(BeEmpty())
	})

	It("creates a new file 0644 and parents 0755, masked by the umask", func() {
		umask := currentUmask()
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "d", "f")

		Expect(fsops.ApplyTarget(target, []byte("hi"), nil, nil)).To(Succeed())
		Expect(fileMode(target)).To(Equal(fs.FileMode(0o644) &^ umask))
		Expect(fileMode(filepath.Join(root, "d"))).To(Equal(fs.FileMode(0o755) &^ umask))
	})

	It("keeps an existing file's mode", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, ".x")
		Expect(os.WriteFile(target, []byte("actual"), 0o600)).To(Succeed())
		Expect(os.Chmod(target, 0o600)).To(Succeed())

		Expect(fsops.ApplyTarget(target, []byte("wanted"), nil, nil)).To(Succeed())
		Expect(os.ReadFile(target)).To(Equal([]byte("wanted")))
		Expect(fileMode(target)).To(Equal(fs.FileMode(0o600)))
	})

	It("replaces a symlink at the target with a real file", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, ".x")
		Expect(os.Symlink("/etc/hostname", target)).To(Succeed())

		Expect(fsops.ApplyTarget(target, []byte("hi"), nil, nil)).To(Succeed())

		info, err := os.Lstat(target)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().IsRegular()).To(BeTrue())
		Expect(os.ReadFile(target)).To(Equal([]byte("hi")))
	})

	It("cleans up the temp file when the rename fails", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, ".x")
		Expect(os.Mkdir(target, 0o755)).To(Succeed())

		Expect(fsops.ApplyTarget(target, []byte("hi"), nil, nil)).Error().To(
			MatchError(ContainSubstring("cannot write")),
		)

		matches, err := filepath.Glob(filepath.Join(root, ".x.keepakonf-*"))
		Expect(err).NotTo(HaveOccurred())
		Expect(matches).To(BeEmpty())
	})

	It("fails when a parent path is not a directory", func() {
		root := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(root, "blocker"), []byte("x"), 0o644)).To(Succeed())

		Expect(fsops.ApplyTarget(filepath.Join(root, "blocker", "child"), []byte("hi"), nil, nil)).Error().To(
			MatchError(ContainSubstring("is not a directory")),
		)
	})

	It("fails when the target has no file name", func() {
		Expect(fsops.ApplyTarget("", []byte("hi"), nil, nil)).Error().To(
			MatchError(ContainSubstring("has no file name")),
		)
	})

	It("chowns the placed file and the directories it creates", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "sub", "owned")
		uid, gid := uint32(os.Geteuid()), uint32(os.Getegid())
		owner := &fsops.Owner{UID: &uid, GID: &gid}

		Expect(fsops.ApplyTarget(target, []byte("x"), nil, owner)).To(Succeed())

		for _, path := range []string{filepath.Join(root, "sub"), target} {
			ownerUID, ownerGID := pathOwner(path)
			Expect(ownerUID).To(Equal(uid), path)
			Expect(ownerGID).To(Equal(gid), path)
		}
	})

	It("applies a declared mode exactly", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, ".x")
		mode := fs.FileMode(0o666)

		Expect(fsops.ApplyTarget(target, []byte("hi"), &mode, nil)).To(Succeed())
		Expect(fileMode(target)).To(Equal(mode))
	})

	It("applies a declared mode over an existing file's mode", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, ".x")
		Expect(os.WriteFile(target, []byte("actual"), 0o644)).To(Succeed())
		Expect(os.Chmod(target, 0o644)).To(Succeed())

		mode := fs.FileMode(0o600)

		Expect(fsops.ApplyTarget(target, []byte("wanted"), &mode, nil)).To(Succeed())
		Expect(fileMode(target)).To(Equal(mode))
	})
})

// currentUmask returns the process umask as a permission mask.
func currentUmask() fs.FileMode {
	GinkgoHelper()

	out, err := exec.Command("sh", "-c", "umask").Output()
	Expect(err).NotTo(HaveOccurred())

	mask, err := strconv.ParseUint(strings.TrimSpace(string(out)), 8, 32)
	Expect(err).NotTo(HaveOccurred())

	return fs.FileMode(mask)
}

// fileMode returns path's permission bits.
func fileMode(path string) fs.FileMode {
	GinkgoHelper()

	info, err := os.Stat(path)
	Expect(err).NotTo(HaveOccurred())

	return info.Mode().Perm()
}

// pathOwner returns path's numeric owner ids.
func pathOwner(path string) (uid, gid uint32) {
	GinkgoHelper()

	info, err := os.Stat(path)
	Expect(err).NotTo(HaveOccurred())

	stat, ok := info.Sys().(*syscall.Stat_t)
	Expect(ok).To(BeTrue())

	return stat.Uid, stat.Gid
}
