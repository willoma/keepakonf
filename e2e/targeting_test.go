package e2e_test

import (
	"fmt"
	"os"
	osuser "os/user"
	"path/filepath"
	"slices"
	"strconv"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// currentOSUser returns the effective account's user record.
func currentOSUser() *osuser.User {
	GinkgoHelper()

	account, err := osuser.LookupId(strconv.Itoa(os.Geteuid()))
	Expect(err).NotTo(HaveOccurred())

	return account
}

// numericID parses an os/user decimal id.
func numericID(text string) uint32 {
	GinkgoHelper()

	id, err := strconv.ParseUint(text, 10, 32)
	Expect(err).NotTo(HaveOccurred())

	return uint32(id)
}

// primaryGroupName returns the effective account's primary group name.
func primaryGroupName() string {
	GinkgoHelper()

	group, err := osuser.LookupGroupId(strconv.Itoa(os.Getegid()))
	Expect(err).NotTo(HaveOccurred())

	return group.Name
}

var _ = Describe("Targeting files at accounts and groups", func() {
	It("reports a '~root' target through the helper", func() {
		if os.Geteuid() == 0 {
			Skip("root reads /root without elevation")
		}

		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", "- type: file\n  path: ~root/x\n  content: hi",
		)

		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		session := runKeepakonfIn(root, 1, "-n")
		Expect(session).To(HaveField("Out.Contents()", And(
			ContainSubstring("/root/x"),
			ContainSubstring("error:"),
		)))
		Expect(filepath.Join(fakes, "argv.log")).To(BeAnExistingFile())
	})

	It("keeps 'user' naming self in plain user scope", func() {
		account := currentOSUser()
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fmt.Sprintf(
				"- type: file\n  path: .x\n  content: hi\n  user: %s\n",
				account.Username,
			),
		)

		GinkgoT().Setenv("PATH", GinkgoT().TempDir())

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("converged")))
		Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
	})

	It("owns an absolute-path file as its declared user", func() {
		account := currentOSUser()
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fmt.Sprintf(
				"- type: file\n  path: %s\n  content: hi\n  user: %s\n",
				target,
				account.Username,
			),
		)

		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("converged")))
		Expect(filepath.Join(fakes, "argv.log")).To(BeAnExistingFile())

		uid, gid := ownerIDs(target)
		Expect(uid).To(Equal(numericID(account.Uid)))
		Expect(gid).To(Equal(numericID(account.Gid)))
	})

	It("applies an own group locally", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fmt.Sprintf(
				"- type: file\n  path: .x\n  content: hi\n  group: %s\n",
				primaryGroupName(),
			),
		)

		GinkgoT().Setenv("PATH", GinkgoT().TempDir())

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("converged")))

		_, gid := ownerIDs(filepath.Join(root, ".x"))
		Expect(gid).To(Equal(uint32(os.Getegid())))
	})

	It("routes a foreign group through the helper", func() {
		if os.Geteuid() == 0 {
			Skip("root chowns any group without elevation")
		}

		groups, err := os.Getgroups()
		Expect(err).NotTo(HaveOccurred())

		if slices.Contains(groups, 0) {
			Skip("the process belongs to the root group")
		}

		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", "- type: file\n  path: .x\n  content: hi\n  group: root\n",
		)

		fakes := sudoOnlyDir()
		GinkgoT().Setenv("PATH", fakes)

		session := runKeepakonfIn(root, 1, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("error:")))
		Expect(filepath.Join(fakes, "argv.log")).To(BeAnExistingFile())
	})

	It("owns an absolute-path file as its declared group", func() {
		root := GinkgoT().TempDir()
		target := filepath.Join(root, "etc", "foo.conf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"sys.yaml", fmt.Sprintf(
				"- type: file\n  path: %s\n  content: hi\n  group: %s\n",
				target,
				primaryGroupName(),
			),
		)

		GinkgoT().Setenv("PATH", sudoOnlyDir())

		session := runKeepakonfIn(root, 0, "-a")
		Expect(session).To(HaveField("Out.Contents()", ContainSubstring("converged")))

		_, gid := ownerIDs(target)
		Expect(gid).To(Equal(uint32(os.Getegid())))
	})

	It("rejects an unknown user as a load error", func() {
		Expect(
			runKeepakonfWithExitCode(2, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", "- type: file\n  path: x\n  content: y\n  user: keepakonf-no-such-user",
			)),
		).To(HaveField("Err.Contents()", ContainSubstring("unknown user")))
	})

	It("rejects an unknown group as a load error", func() {
		Expect(
			runKeepakonfWithExitCode(2, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", "- type: file\n  path: x\n  content: y\n  group: keepakonf-no-such-group",
			)),
		).To(HaveField("Err.Contents()", ContainSubstring("unknown group")))
	})
})
