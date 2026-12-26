package e2e_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Applying drift", func() {
	It("converges with --apply and is idempotent", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"gtk.yaml", fileGroup(".config/gtk-3.0/bookmarks", "hi"),
		)

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("gtk: converged")))
		Expect(os.ReadFile(filepath.Join(root, ".config", "gtk-3.0", "bookmarks"))).To(Equal([]byte("hi")))

		Expect(runKeepakonfIn(root, 0)).To(
			HaveField("Out.Contents()", ContainSubstring("everything conforms")),
		)
	})

	It("creates missing parents and applies default modes, masked by the umask", func() {
		root := GinkgoT().TempDir()
		writeConfig(root, "keepakonf.yaml", "", "a.yaml", fileGroup("d/e/f", "hi"))

		umask := currentUmask()

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("a: converged")))

		target := filepath.Join(root, "d", "e", "f")
		Expect(os.ReadFile(target)).To(Equal([]byte("hi")))
		Expect(fileMode(target)).To(Equal(fs.FileMode(0o644) &^ umask))
		Expect(fileMode(filepath.Join(root, "d"))).To(Equal(fs.FileMode(0o755) &^ umask))
		Expect(fileMode(filepath.Join(root, "d", "e"))).To(Equal(fs.FileMode(0o755) &^ umask))
	})

	It("keeps an existing file's mode", func() {
		root := GinkgoT().TempDir()
		writeConfig(root, "keepakonf.yaml", "", "a.yaml", fileGroup(".x", "wanted"))

		target := filepath.Join(root, ".x")
		seedHome(root, ".x", "actual")
		Expect(os.Chmod(target, 0o600)).To(Succeed())

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("a: converged")))
		Expect(os.ReadFile(target)).To(Equal([]byte("wanted")))
		Expect(fileMode(target)).To(Equal(fs.FileMode(0o600)))
	})

	It("replaces a symlink at the target with a real file", func() {
		root := GinkgoT().TempDir()
		writeConfig(root, "keepakonf.yaml", "", "a.yaml", fileGroup(".x", "hi"))

		target := filepath.Join(root, ".x")
		Expect(os.Symlink("/etc/hostname", target)).To(Succeed())

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("a: converged")))

		info, err := os.Lstat(target)
		Expect(err).NotTo(HaveOccurred())
		Expect(info.Mode().IsRegular()).To(BeTrue())
		Expect(os.ReadFile(target)).To(Equal([]byte("hi")))
	})

	It("reports a check error without hiding other groups' drift", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fileGroup("blocker/child", "hi"),
			"b.yaml", fileGroup(".y", "yo"),
		)

		// `blocker` is a regular file — stat of blocker/child fails ENOTDIR.
		seedHome(root, "blocker", "not a dir")

		session := runKeepakonfIn(root, 1, "-a")
		Expect(session).To(HaveField("Out.Contents()", And(
			ContainSubstring("error:"),
			ContainSubstring("b: converged"),
		)))
		Expect(os.ReadFile(filepath.Join(root, ".y"))).To(Equal([]byte("yo")))
	})

	It("aborts its group only on an apply failure", func() {
		if os.Geteuid() == 0 {
			Skip("permission checks don't hold as root")
		}

		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fileGroup("ro/child", "hi")+"\n"+fileGroup("skipped", "x"),
			"b.yaml", fileGroup(".y", "yo"),
		)

		// `ro` is read-only — ro/child is drifted (missing) but its write fails.
		ro := filepath.Join(root, "ro")
		Expect(os.Mkdir(ro, 0o755)).To(Succeed())
		Expect(os.Chmod(ro, 0o555)).To(Succeed())
		DeferCleanup(func() { Expect(os.Chmod(ro, 0o755)).To(Succeed()) })

		session := runKeepakonfIn(root, 1, "-a")
		Expect(session).To(HaveField("Out.Contents()", And(
			ContainSubstring("a: aborted"),
			ContainSubstring("b: converged"),
		)))
		Expect(filepath.Join(root, "skipped")).NotTo(BeAnExistingFile())
		Expect(os.ReadFile(filepath.Join(root, ".y"))).To(Equal([]byte("yo")))
	})

	It("blocks the whole group when a directive check fails", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fileGroup("blocker/child", "hi")+"\n"+fileGroup("skipped", "x"),
			"b.yaml", fileGroup(".y", "yo"),
		)

		// `blocker` is a regular file — blocker/child can't be checked, so the
		// whole group is blocked: `skipped` must not be applied either.
		seedHome(root, "blocker", "not a dir")

		session := runKeepakonfIn(root, 1, "-a")
		Expect(session).To(HaveField("Out.Contents()", And(
			ContainSubstring("a: blocked"),
			ContainSubstring("b: converged"),
		)))
		Expect(filepath.Join(root, "skipped")).NotTo(BeAnExistingFile())
		Expect(os.ReadFile(filepath.Join(root, ".y"))).To(Equal([]byte("yo")))
	})

	Context("on a TTY", func() {
		It("applies drift when the user answers yes", func() {
			root := GinkgoT().TempDir()
			writeConfig(root, "keepakonf.yaml", "", "a.yaml", fileGroup(".x", "hi"))

			runKeepakonfOnTTY(root, 0, "y\n")

			Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
		})

		It("leaves drift when the user answers no", func() {
			root := GinkgoT().TempDir()
			writeConfig(root, "keepakonf.yaml", "", "a.yaml", fileGroup(".x", "hi"))

			session := runKeepakonfOnTTY(root, 1, "n\n")

			Expect(session).To(HaveField("Out.Contents()", ContainSubstring("Apply?")))
			Expect(filepath.Join(root, ".x")).NotTo(BeAnExistingFile())
		})

		It("never prompts when --no-apply is passed", func() {
			root := GinkgoT().TempDir()
			writeConfig(root, "keepakonf.yaml", "", "a.yaml", fileGroup(".x", "hi"))

			session := runKeepakonfOnTTY(root, 1, "y\n", "-n")

			Expect(session).To(HaveField("Out.Contents()", Not(ContainSubstring("Apply?"))))
			Expect(filepath.Join(root, ".x")).NotTo(BeAnExistingFile())
		})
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
