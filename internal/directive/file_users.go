package directive

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"strconv"
)

// account is a local account — its ids and home directory.
type account struct {
	name string
	uid  uint32
	gid  uint32
	home string
}

// Static account lookup errors.
var (
	errUnknownUser  = errors.New("unknown user")
	errUnknownGroup = errors.New("unknown group")
	errMalformedUID = errors.New("malformed uid")
	errMalformedGID = errors.New("malformed gid")
)

// lookupUser looks up an account by name.
func lookupUser(name string) (account, error) {
	record, err := user.Lookup(name)
	if err != nil {
		if _, unknown := errors.AsType[user.UnknownUserError](err); unknown {
			return account{}, fmt.Errorf("%w '%s'", errUnknownUser, name)
		}

		return account{}, fmt.Errorf("cannot look up user '%s': %w", name, err)
	}

	uid, err := parseAccountID(record.Uid, name, errMalformedUID)
	if err != nil {
		return account{}, err
	}

	gid, err := parseAccountID(record.Gid, name, errMalformedGID)
	if err != nil {
		return account{}, err
	}

	return account{
		name: record.Username,
		uid:  uid,
		gid:  gid,
		home: record.HomeDir,
	}, nil
}

// lookupGroup looks up a group's gid by name.
func lookupGroup(name string) (uint32, error) {
	group, err := user.LookupGroup(name)
	if err != nil {
		if _, unknown := errors.AsType[user.UnknownGroupError](err); unknown {
			return 0, fmt.Errorf("%w '%s'", errUnknownGroup, name)
		}

		return 0, fmt.Errorf("cannot look up group '%s': %w", name, err)
	}

	gid, err := strconv.ParseUint(group.Gid, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%w for group '%s'", errMalformedGID, name)
	}

	return uint32(gid), nil
}

// processGroups returns the gids this process may chgrp into without
// privileges — the effective gid plus the supplementary groups.
func processGroups() ([]uint32, error) {
	ids, err := os.Getgroups()
	if err != nil {
		return nil, fmt.Errorf("cannot read process groups: %w", err)
	}

	groups := make([]uint32, 0, len(ids)+1)
	//nolint:gosec // G115: unix gids fit uint32; Go's API widens them to int
	groups = append(groups, uint32(os.Getegid()))

	for _, id := range ids {
		//nolint:gosec // G115: kernel gids fit uint32
		groups = append(groups, uint32(id))
	}

	return groups, nil
}

// parseAccountID parses a decimal uid or gid from an account record.
func parseAccountID(text, name string, malformed error) (uint32, error) {
	id, err := strconv.ParseUint(text, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%w for user '%s'", malformed, name)
	}

	return uint32(id), nil
}
