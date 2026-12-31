package directive

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/willoma/keepakonf/internal/elevate"
)

type (
	// Target is where a `file` directive lands.
	Target interface {
		// abs returns the absolute managed path under home.
		abs(home string) string
		// owner returns the ownership a write enforces.
		owner() *elevate.Owner
	}

	// HomeTarget is a path under the effective account's home — user
	// scope. Owner is set only by `group:`; RootWrite routes the write
	// through the helper when that group is not chgrp-able unprivileged.
	HomeTarget struct {
		// Rel is the cleaned path relative to home.
		Rel string
		// Owner is the ownership a write enforces — nil for no override.
		Owner *elevate.Owner
		// RootWrite reports whether the write needs the system helper.
		RootWrite bool
	}

	// SystemTarget is an absolute path — system scope or another account's
	// home; check and apply run through the system helper.
	SystemTarget struct {
		// Path is the absolute managed path.
		Path string
		// Owner is the ownership a root-mediated write enforces — nil
		// lands root:root.
		Owner *elevate.Owner
	}

	// targetArgs are the ownership-affecting file arguments after the
	// default-argument cascade.
	targetArgs struct {
		userName string
		group    uint32
		hasUser  bool
		hasGroup bool
	}
)

// Static target-resolution errors.
var errTargetUserMismatch = errors.New("target user mismatch")

func (target HomeTarget) abs(home string) string {
	return filepath.Join(home, target.Rel)
}

func (target HomeTarget) owner() *elevate.Owner {
	return target.Owner
}

func (target SystemTarget) abs(string) string {
	return target.Path
}

func (target SystemTarget) owner() *elevate.Owner {
	return target.Owner
}

// resolveTarget validates and normalizes `path:` + `user:` + `group:`
// into the file's target. `~/` prefixes and plain relative paths resolve
// under the target user's home; `~user/` names a target account like
// `user:` does (they must agree); absolute paths are system scope —
// `user:`/`group:` then only set ownership. `..` is resolved and escaping
// home is an error.
func (file *File) resolveTarget(raw string, args targetArgs) error {
	if strings.HasPrefix(raw, "/") {
		return file.resolveAbsoluteTarget(raw, args)
	}

	named, rel := splitTilde(raw)
	if named != "" && args.hasUser && named != args.userName {
		return fmt.Errorf(
			"%w: 'path' targets ~%s but 'user' is '%s'",
			errTargetUserMismatch,
			named,
			args.userName,
		)
	}

	if named != "" {
		args.userName, args.hasUser = named, true
	}

	cleaned := path.Clean(rel)
	switch {
	case cleaned == ".":
		return errPathEmpty
	case cleaned == ".." || strings.HasPrefix(cleaned, "../"):
		return errPathEscapesHome
	}

	return file.resolveHomeTarget(cleaned, args)
}

// resolveAbsoluteTarget resolves an absolute path — system scope, where
// `user:`/`group:` only override ownership.
func (file *File) resolveAbsoluteTarget(raw string, args targetArgs) error {
	target := SystemTarget{Path: raw}
	if args.hasUser || args.hasGroup {
		owner, err := absoluteOwner(args)
		if err != nil {
			return err
		}

		target.Owner = owner
	}

	file.Target = target

	return nil
}

// resolveHomeTarget resolves a relative home path — plain user scope for
// the effective account, or system scope under another account's home.
func (file *File) resolveHomeTarget(rel string, args targetArgs) error {
	var targetAccount account

	if args.hasUser {
		resolved, err := lookupUser(args.userName)
		if err != nil {
			return err
		}

		targetAccount = resolved
	}

	if args.hasUser && int(targetAccount.uid) != os.Geteuid() {
		file.Target = otherAccountTarget(rel, targetAccount, args)

		return nil
	}

	target := HomeTarget{Rel: rel}
	if args.hasGroup {
		owner, rootWrite, err := homeOwner(args.group)
		if err != nil {
			return err
		}

		target.Owner = owner
		target.RootWrite = rootWrite
	}

	file.Target = target

	return nil
}

// splitTilde splits a home path into its named account and relative part.
// `~` and `~/…` name no account; plain relative paths pass through.
func splitTilde(raw string) (name, rel string) {
	if raw == "~" {
		return "", ""
	}

	if rest, found := strings.CutPrefix(raw, "~/"); found {
		return "", rest
	}

	if rest, found := strings.CutPrefix(raw, "~"); found {
		name, rel, found := strings.Cut(rest, "/")
		if found {
			return name, rel
		}

		return name, ""
	}

	return "", raw
}
