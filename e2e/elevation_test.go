package e2e_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Running system-scope directives", func() {
	It("checks an absolute path locally without elevation", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fileGroup(target, "hi"),
		)

		GinkgoT().Setenv("PATH", GinkgoT().TempDir())

		session := runKeepakonfIn(root, 1)
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring(target+": missing")))
	})

	It("applies an absolute path through the helper", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fmt.Sprintf("- type: file\n  path: %s\n  content: hi\n  mode: \"600\"\n", target),
		)

		GinkgoT().Setenv("PATH", sudoOnlyDir())

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("sys: converged")))
		Expect(os.ReadFile(target)).To(Equal([]byte("hi")))
		Expect(fileMode(target)).To(Equal(fs.FileMode(0o600)))
	})

	It("never elevates for a conforming system directive", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		Expect(os.MkdirAll(filepath.Dir(target), 0o755)).To(Succeed())
		Expect(os.WriteFile(target, []byte("hi"), 0o644)).To(Succeed())
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fileGroup(target, "hi"),
		)

		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("everything conforms")))
		Expect(filepath.Join(fakes, "argv.log")).NotTo(BeAnExistingFile())
	})

	It("never elevates for user-scope drift beside a conforming system directive", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		Expect(os.MkdirAll(filepath.Dir(target), 0o755)).To(Succeed())
		Expect(os.WriteFile(target, []byte("hi"), 0o644)).To(Succeed())
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fileGroup(target, "hi"),
			"a.yaml", fileGroup(".x", "hi"),
		)

		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("a: converged")))
		Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
		Expect(filepath.Join(fakes, "argv.log")).NotTo(BeAnExistingFile())
	})

	It("reports elevation unavailable when applying with no front-end", func() {
		if os.Geteuid() == 0 {
			Skip("root spawns the helper directly")
		}

		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fileGroup(target, "hi"),
		)

		GinkgoT().Setenv("PATH", GinkgoT().TempDir())

		session := runKeepakonfIn(root, 1, "-a")
		Expect(session).To(HaveField("Out.Contents()", And(
			ContainSubstring("not applied: elevation unavailable"),
			ContainSubstring("sudo keepakonf"),
		)))
		Expect(target).NotTo(BeAnExistingFile())
	})

	It("reports a restricted read cleanly through the helper", func() {
		if os.Geteuid() == 0 {
			Skip("root reads restricted targets")
		}

		root := GinkgoT().TempDir()
		locked := filepath.Join(root, "locked")
		Expect(os.Mkdir(locked, 0o755)).To(Succeed())
		DeferCleanup(func() { Expect(os.Chmod(locked, 0o755)).To(Succeed()) })
		Expect(os.Chmod(locked, 0o000)).To(Succeed())

		target := filepath.Join(locked, "f")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fileGroup(target, "hi"),
		)

		GinkgoT().Setenv("PATH", sudoOnlyDir())

		session := runKeepakonfIn(root, 1, "-n")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("error:")))
	})

	It("never elevates for a when-skipped system directive", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fmt.Sprintf(
				"- type: file\n  path: %s\n  content: hi\n  when: {confdir: /nonexistent/definitely}\n",
				target,
			),
		)

		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("everything conforms")))
		Expect(filepath.Join(fakes, "argv.log")).NotTo(BeAnExistingFile())
	})
})
