package directive

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/willoma/keepakonf/internal/elevate"
)

// otherAccountTarget builds the system target of a file under another
// account's home — owned by that account, with `group:` overriding its
// primary gid.
func otherAccountTarget(rel string, acct account, args targetArgs) SystemTarget {
	uid := acct.uid
	gid := acct.gid

	if args.hasGroup {
		gid = args.group
	}

	return SystemTarget{
		Path:  filepath.Join(acct.home, rel),
		Owner: &elevate.Owner{UID: &uid, GID: &gid},
	}
}

// absoluteOwner builds the ownership override of an absolute path.
// `user:` sets both sides; `group:` overrides only the gid.
func absoluteOwner(args targetArgs) (*elevate.Owner, error) {
	owner := &elevate.Owner{}
	if args.hasUser {
		acct, err := lookupUser(args.userName)
		if err != nil {
			return nil, err
		}

		uid, gid := acct.uid, acct.gid
		owner.UID = &uid
		owner.GID = &gid
	}

	if args.hasGroup {
		gid := args.group
		owner.GID = &gid
	}

	return owner, nil
}

// homeOwner builds the ownership override of the effective account's own
// file. A chgrp-able group applies in-process; another group routes the
// write through the helper and chowns back to the effective uid.
func homeOwner(group uint32) (owner *elevate.Owner, rootWrite bool, err error) {
	groups, err := processGroups()
	if err != nil {
		return nil, false, err
	}

	rootWrite = os.Geteuid() != 0 && !slices.Contains(groups, group)
	owner = &elevate.Owner{GID: &group}

	if rootWrite {
		//nolint:gosec // G115: unix uids are uint32 values in Go's int representation
		uid := uint32(os.Geteuid())
		owner.UID = &uid
	}

	return owner, rootWrite, nil
}
