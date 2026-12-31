package directive_test

import (
	"os"
	"path/filepath"
	"slices"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/directive"
)

var _ = Describe("Targeting a file directive at accounts and groups", func() {
	It("resolves 'user' under that account's home", func() {
		parsed, err := parseFile("path: ~/.ssh/config\ncontent: x\nuser: root\n")
		Expect(err).NotTo(HaveOccurred())

		expectRootHomeResolution(parsed, ".ssh/config")
	})

	It("resolves a '~user' path under that account's home", func() {
		parsed, err := parseFile("path: ~root/x\ncontent: x\n")
		Expect(err).NotTo(HaveOccurred())

		expectRootHomeResolution(parsed, "x")
	})

	It("rejects a '~user' path and 'user' that disagree", func() {
		_, err := parseFile("path: ~root/x\ncontent: x\nuser: daemon\n")
		Expect(err).To(MatchError(And(
			ContainSubstring("~root"),
			ContainSubstring("daemon"),
		)))
	})

	It("accepts a '~user' path and 'user' that agree", func() {
		parsed, err := parseFile("path: ~root/x\ncontent: x\nuser: root\n")
		Expect(err).NotTo(HaveOccurred())

		expectRootHomeResolution(parsed, "x")
	})

	It("uses 'user' as an ownership override on an absolute path", func() {
		root := lookupTestAccount("root")

		parsed, err := parseFile("path: /etc/fstab\ncontent: x\nuser: root\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.SystemTarget{
			Path:  "/etc/fstab",
			Owner: accountOwner(root),
		})))
	})

	It("uses 'group' as a gid-only override on an absolute path", func() {
		parsed, err := parseFile("path: /etc/fstab\ncontent: x\ngroup: root\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.SystemTarget{
			Path:  "/etc/fstab",
			Owner: gidOwner(0),
		})))
	})

	It("lets 'group' override a target account's primary gid", func() {
		name, gid := groupOtherThanRoot()

		parsed, err := parseFile("path: /etc/fstab\ncontent: x\nuser: root\ngroup: " + name + "\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.SystemTarget{
			Path:  "/etc/fstab",
			Owner: uidGIDOwner(0, gid),
		})))
	})

	It("keeps 'user' naming the effective account in plain user scope", func() {
		account := currentAccount()

		parsed, err := parseFile("path: ~/x\ncontent: y\nuser: " + account.name + "\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.HomeTarget{Rel: "x"})))
	})

	It("keeps a group in the process's groups local", func() {
		name := primaryGroupName()
		gid := uint32(os.Getegid())

		parsed, err := parseFile("path: x\ncontent: y\ngroup: " + name + "\n")
		Expect(err).NotTo(HaveOccurred())

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.HomeTarget{
			Rel:   "x",
			Owner: gidOwner(gid),
		})))
	})

	It("routes a group outside the process's groups through the helper", func() {
		groups := testProcessGroups()

		if os.Geteuid() != 0 && slices.Contains(groups, 0) {
			Skip("the process belongs to the root group")
		}

		parsed, err := parseFile("path: x\ncontent: y\ngroup: root\n")
		Expect(err).NotTo(HaveOccurred())

		if os.Geteuid() == 0 {
			Expect(parsed).To(HaveField("Kind.Target", Equal(directive.HomeTarget{
				Rel:   "x",
				Owner: gidOwner(0),
			})))

			return
		}

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.HomeTarget{
			Rel:       "x",
			Owner:     uidGIDOwner(uint32(os.Geteuid()), 0),
			RootWrite: true,
		})))
	})

	It("applies 'group' to a '~user' target as an override", func() {
		name, gid := groupOtherThanRoot()

		parsed, err := parseFile("path: ~root/x\ncontent: y\ngroup: " + name + "\n")
		Expect(err).NotTo(HaveOccurred())

		if os.Geteuid() == 0 {
			Expect(parsed).To(HaveField("Kind.Target", Equal(directive.HomeTarget{
				Rel:   "x",
				Owner: gidOwner(gid),
			})))

			return
		}

		root := lookupTestAccount("root")

		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.SystemTarget{
			Path:  filepath.Join(root.home, "x"),
			Owner: uidGIDOwner(root.uid, gid),
		})))
	})

	DescribeTable("when a user name is unknown",
		func(y string) {
			_, err := parseFile(y)
			Expect(err).To(MatchError(ContainSubstring("unknown user")))
		},
		Entry("rejects an unknown 'user'", "path: x\ncontent: y\nuser: keepakonf-no-such-user\n"),
		Entry("rejects an unknown '~user'", "path: ~keepakonf-no-such-user/x\ncontent: y\n"),
	)

	DescribeTable("when 'user' is not a nonempty string",
		func(value string) {
			_, err := parseFile("path: x\ncontent: y\nuser: " + value + "\n")
			Expect(err).To(MatchError(ContainSubstring("'user'")))
		},
		Entry("rejects an empty string", "''"),
		Entry("rejects a number", "42"),
		Entry("rejects a list", "[x]"),
	)

	DescribeTable("when 'group' is invalid",
		func(value, expected string) {
			_, err := parseFile("path: x\ncontent: y\ngroup: " + value + "\n")
			Expect(err).To(MatchError(ContainSubstring(expected)))
		},
		Entry("rejects an empty string", "''", "'group'"),
		Entry("rejects a number", "42", "'group'"),
		Entry("rejects a list", "[x]", "'group'"),
		Entry("rejects an unknown group", "keepakonf-no-such-group", "unknown group"),
	)
})
