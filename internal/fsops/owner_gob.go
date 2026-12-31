package fsops

import (
	"encoding/binary"
	"errors"
)

// Owner gob values start with a presence bitmask, followed by each present
// id as big-endian uint32. Presence bits keep root's zero uid/gid distinct
// from an unset side — gob otherwise drops zero values through pointers.
const (
	ownerUIDPresent = 1
	ownerGIDPresent = 2
	ownerMask       = ownerUIDPresent | ownerGIDPresent
)

// errOwnerEncoding reports a malformed serialized owner.
var errOwnerEncoding = errors.New("malformed owner encoding")

// GobEncode serializes owner with explicit uid/gid presence bits.
func (owner Owner) GobEncode() ([]byte, error) {
	data := make([]byte, 1, 9)
	if owner.UID != nil {
		data[0] |= ownerUIDPresent
	}

	if owner.GID != nil {
		data[0] |= ownerGIDPresent
	}

	if owner.UID != nil {
		data = binary.BigEndian.AppendUint32(data, *owner.UID)
	}

	if owner.GID != nil {
		data = binary.BigEndian.AppendUint32(data, *owner.GID)
	}

	return data, nil
}

// GobDecode deserializes owner, preserving unset sides as nil.
func (owner *Owner) GobDecode(data []byte) error {
	if len(data) == 0 || data[0]&^ownerMask != 0 {
		return errOwnerEncoding
	}

	*owner = Owner{}
	bits, pos := data[0], 1

	if bits&ownerUIDPresent != 0 {
		if len(data) < pos+4 {
			return errOwnerEncoding
		}

		uid := binary.BigEndian.Uint32(data[pos : pos+4])
		owner.UID = &uid
		pos += 4
	}

	if bits&ownerGIDPresent != 0 {
		if len(data) < pos+4 {
			return errOwnerEncoding
		}

		gid := binary.BigEndian.Uint32(data[pos : pos+4])
		owner.GID = &gid
		pos += 4
	}

	if pos != len(data) {
		return errOwnerEncoding
	}

	return nil
}
