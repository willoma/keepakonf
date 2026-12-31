package directive_test

import (
	"os"
	osuser "os/user"
	"path/filepath"
	"strconv"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/willoma/keepakonf/internal/directive"
	"github.com/willoma/keepakonf/internal/elevate"
)

// testAccount is a local account the specs compare resolutions against —
// read through os/user directly, independently of the implementation.
type testAccount struct {
	name string
	uid  uint32
	gid  uint32
	home string
}

// lookupTestAccount resolves name through the standard library.
func lookupTestAccount(name string) testAccount {
	GinkgoHelper()

	record, err := osuser.Lookup(name)
	Expect(err).NotTo(HaveOccurred())

	uid, err := strconv.ParseUint(record.Uid, 10, 32)
	Expect(err).NotTo(HaveOccurred())

	gid, err := strconv.ParseUint(record.Gid, 10, 32)
	Expect(err).NotTo(HaveOccurred())

	return testAccount{
		name: record.Username,
		uid:  uint32(uid),
		gid:  uint32(gid),
		home: record.HomeDir,
	}
}

// testProcessGroups returns the effective gid plus supplementary groups.
func testProcessGroups() []uint32 {
	GinkgoHelper()

	ids, err := os.Getgroups()
	Expect(err).NotTo(HaveOccurred())

	groups := make([]uint32, 1, len(ids)+1)
	groups[0] = uint32(os.Getegid())

	for _, id := range ids {
		groups = append(groups, uint32(id))
	}

	return groups
}

// accountOwner builds the full owner expectation for acct.
func accountOwner(acct testAccount) *elevate.Owner {
	uid, gid := acct.uid, acct.gid

	return &elevate.Owner{UID: &uid, GID: &gid}
}

// gidOwner builds an owner expectation changing only the gid.
func gidOwner(gid uint32) *elevate.Owner {
	return &elevate.Owner{GID: &gid}
}

// uidGIDOwner builds an owner expectation changing both ids.
func uidGIDOwner(uid, gid uint32) *elevate.Owner {
	return &elevate.Owner{UID: &uid, GID: &gid}
}

// currentAccount looks up the effective account.
func currentAccount() testAccount {
	GinkgoHelper()

	record, err := osuser.LookupId(strconv.Itoa(os.Geteuid()))
	Expect(err).NotTo(HaveOccurred())

	return lookupTestAccount(record.Username)
}

// primaryGroupName returns the effective group's name.
func primaryGroupName() string {
	GinkgoHelper()

	group, err := osuser.LookupGroupId(strconv.Itoa(os.Getegid()))
	Expect(err).NotTo(HaveOccurred())

	return group.Name
}

// groupOtherThanRoot returns a local group whose gid is not zero.
func groupOtherThanRoot() (name string, gid uint32) {
	GinkgoHelper()

	content, err := os.ReadFile("/etc/group")
	Expect(err).NotTo(HaveOccurred())

	for line := range strings.Lines(string(content)) {
		fields := strings.Split(strings.TrimSpace(line), ":")
		if len(fields) < 3 {
			continue
		}

		gid, err := strconv.ParseUint(fields[2], 10, 32)
		if err != nil || gid == 0 {
			continue
		}

		if _, err := osuser.LookupGroup(fields[0]); err == nil {
			return fields[0], uint32(gid)
		}
	}

	Skip("no local group other than root")

	return "", 0
}

// expectRootHomeResolution asserts root's home resolution whether the
// specs run as root (plain user scope) or not (system scope).
func expectRootHomeResolution(parsed *directive.Directive, rel string) {
	GinkgoHelper()

	if os.Geteuid() == 0 {
		Expect(parsed).To(HaveField("Kind.Target", Equal(directive.HomeTarget{Rel: rel})))

		return
	}

	root := lookupTestAccount("root")

	Expect(parsed).To(HaveField("Kind.Target", Equal(directive.SystemTarget{
		Path:  filepath.Join(root.home, rel),
		Owner: accountOwner(root),
	})))
}
